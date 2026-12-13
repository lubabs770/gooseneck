package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lubabs770/gooseneck/player/internal/catalog"
	"github.com/lubabs770/gooseneck/player/internal/config"
	"github.com/lubabs770/gooseneck/player/internal/store"
	"github.com/lubabs770/gooseneck/player/internal/ytm"
)

func testLib(t *testing.T) *Lib {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cat := catalog.New([]catalog.Artist{{ID: "UCabc", Name: "Benny Friedman"}})
	return &Lib{Cfg: config.Config{DownloadDir: filepath.Join(dir, "music")}, Cat: cat, DB: db}
}

func TestFolderArtist(t *testing.T) {
	l := testLib(t)
	for _, c := range []struct {
		song ytm.Song
		want string
	}{
		// the catalog name wins over whatever the credit says
		{ytm.Song{Artist: "Benny Friedman & Yaakov Shwekey", ArtistID: "UCabc"}, "Benny Friedman"},
		{ytm.Song{Artist: "Benny Friedman, Ishay Ribo", ArtistID: "UCabc"}, "Benny Friedman"},
		// not in the catalog: the first credited artist
		{ytm.Song{Artist: "Simon & Garfunkel"}, "Simon & Garfunkel"}, // "&" can be in a name
		{ytm.Song{Artist: "Ishay Ribo, Motty Steinmetz"}, "Ishay Ribo"},
		{ytm.Song{Artist: "Ishay Ribo feat. Shulem"}, "Ishay Ribo"},
		{ytm.Song{Artist: "Shalsheles"}, "Shalsheles"},
	} {
		if got := folderArtist(l.Cat, c.song); got != c.want {
			t.Errorf("folderArtist(%q) = %q, want %q", c.song.Artist, got, c.want)
		}
	}
	// two tracks of one album with different credits share a folder
	a := l.trackPath(l.Cat, ytm.Song{VideoID: "aaaaaaaaaaa", Title: "One", Artist: "Benny Friedman", ArtistID: "UCabc", Album: "Kol", Index: 1})
	b := l.trackPath(l.Cat, ytm.Song{VideoID: "bbbbbbbbbbb", Title: "Two", Artist: "Benny Friedman & Shwekey", ArtistID: "UCabc", Album: "Kol", Index: 2})
	if filepath.Dir(a) != filepath.Dir(b) {
		t.Errorf("one album, two folders: %s vs %s", filepath.Dir(a), filepath.Dir(b))
	}
	if filepath.Base(a) != "01 - One [aaaaaaaaaaa]" {
		t.Errorf("file name %q", filepath.Base(a))
	}
}

func TestReconcileMissingFolderKeepsRecords(t *testing.T) {
	l := testLib(t)
	l.DB.PutDownload("kept0000000", filepath.Join(l.Cfg.Downloads(), "x [kept0000000].m4a"), 5)
	l.Reconcile(l.Cfg.Downloads(), 0) // the folder doesn't exist (drive not plugged in)
	if l.DB.DownloadPath("kept0000000") == "" {
		t.Error("records dropped while the music folder was missing")
	}
}

func TestReconcile(t *testing.T) {
	l := testLib(t)
	root := l.Cfg.Downloads()
	write := func(rel string, age time.Duration) string {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("audio"), 0o644)
		os.Chtimes(p, time.Now().Add(-age), time.Now().Add(-age))
		return p
	}
	kept := write("Ärtist/שלום Album/01 - שלום [kept0000000].m4a", 0)
	moved := write("Somewhere Else/02 - Moved [moved000000].m4a", 0)
	found := write("Found Artist/Kol/03 - Found [found000000].m4a", 0)
	oldPart := write("Ärtist/שלום Album/04 - Cut [cut00000000].m4a.part", 2*time.Hour)
	newPart := write("Ärtist/שלום Album/05 - Going [going000000].f140.m4a.part", 0)
	theirs := write("Other/album.zip.part", 2*time.Hour) // not ours: never deleted
	sidecar := write("Other/Cover [sidecar0000].jpg", 0) // not audio: never adopted
	_ = sidecar

	l.DB.PutDownload("kept0000000", kept, 5)
	l.DB.PutDownload("moved000000", filepath.Join(root, "Ärtist", "old place [moved000000].m4a"), 5)
	l.DB.PutDownload("gone0000000", filepath.Join(root, "Ärtist", "deleted [gone0000000].m4a"), 5)

	l.Reconcile(root, 0)

	for id, want := range map[string]string{"kept0000000": kept, "moved000000": moved, "found000000": found, "gone0000000": ""} {
		if got := l.DB.DownloadPath(id); got != want {
			t.Errorf("%s recorded at %q, want %q", id, got, want)
		}
	}
	if tr, ok := l.DB.Track("found000000"); !ok || tr.Title != "Found" || tr.Artist != "Found Artist" || tr.Album != "Kol" {
		t.Errorf("metadata from path: %+v %v", tr, ok)
	}
	if _, err := os.Stat(oldPart); err == nil {
		t.Error("an old .part leftover was kept")
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Error("another program's .part was deleted")
	}
	if l.DB.DownloadPath("sidecar0000") != "" {
		t.Error("a non-audio file was adopted as a download")
	}
	if _, err := os.Stat(newPart); err != nil {
		t.Error("a fresh .part (download in progress) was deleted")
	}
	if l.LocalPath("moved000000") != moved || l.LocalPath("gone0000000") != "" {
		t.Error("LocalPath disagrees with disk")
	}
}
