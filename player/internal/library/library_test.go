package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lubabs770/gooseneck/player/internal/ytm"
)

func page() *ytm.Artist {
	return &ytm.Artist{Name: "8th Day",
		Albums:  []ytm.Release{{BrowseID: "A1", Title: "Lucky"}, {BrowseID: "A2", Title: "Stronger Closer"}, {BrowseID: "A3", Title: "Slow Down, Vol. 7"}},
		Singles: []ytm.Release{{BrowseID: "S1", Title: "Lucky Abba Mashup"}, {BrowseID: "S2", Title: "Tut Altz"}},
	}
}

func TestResolveRelease(t *testing.T) {
	for q, want := range map[string]string{
		"lucky": "A1", // exact beats the longer "Lucky Abba Mashup"
		"2":     "A2", // by number, albums then singles
		"5":     "S2",
		"tut":   "S2",
		"S1":    "S1", // by browse id
		"slow":  "A3",
	} {
		r, err := ResolveRelease(page(), q)
		if err != nil || r.BrowseID != want {
			t.Errorf("ResolveRelease(%q) = %v, %v; want %s", q, r.BrowseID, err, want)
		}
	}
	if _, err := ResolveRelease(page(), "zzqq"); err == nil {
		t.Error("nonsense should not resolve")
	}
}

func TestResolveTrack(t *testing.T) {
	tracks := []ytm.Song{{VideoID: "a", Title: "Lucky"}, {VideoID: "b", Title: "Rollin"}, {VideoID: "c", Title: "Elika D'meir"}}
	for q, want := range map[string]int{"2": 1, "rollin": 1, "elika": 2, "c": 2} {
		i, err := ResolveTrack(tracks, q)
		if err != nil || i != want {
			t.Errorf("ResolveTrack(%q) = %d, %v; want %d", q, i, err, want)
		}
	}
}

func TestShuffledKeepsSongs(t *testing.T) {
	in := []ytm.Song{{VideoID: "a"}, {VideoID: "b"}, {VideoID: "c"}, {VideoID: "d"}}
	out := shuffled(in)
	if len(out) != len(in) || in[0].VideoID != "a" {
		t.Fatal("shuffled must copy, not mutate")
	}
	seen := map[string]bool{}
	for _, s := range out {
		seen[s.VideoID] = true
	}
	if len(seen) != 4 {
		t.Fatal("shuffled lost songs")
	}
}

func TestMix(t *testing.T) {
	song := func(artist, id string) ytm.Song { return ytm.Song{VideoID: id, Artist: artist} }
	pool := [][]ytm.Song{
		{song("seed", "s1"), song("seed", "s2"), song("seed", "s3"), song("seed", "s1")},
		{song("a", "a1"), song("a", "a2")},
		{song("b", "b1"), song("b", "b2")},
	}
	out := mix(pool, 100)
	if len(out) != 7 {
		t.Fatalf("mix len = %d, want 7 unique songs", len(out))
	}
	if out[0].Artist != "seed" {
		t.Fatal("mix should open with the seed artist")
	}
	for i := 1; i < len(out); i++ {
		if out[i].VideoID == out[i-1].VideoID {
			t.Fatal("repeated video")
		}
	}
	if got := mix([][]ytm.Song{{song("x", "1"), song("x", "2"), song("x", "3")}}, 2); len(got) != 2 {
		t.Fatalf("size cap: %d", len(got))
	}
}

func TestTrackPathAndClean(t *testing.T) {
	t.Setenv("GOOSENECK_HOME", "/x")
	l := &Lib{}
	got := l.trackPath(nil, ytm.Song{VideoID: "abcdefghijk", Title: "AC/DC: Why?", Artist: "A, B & C", Album: "Best", Index: 3})
	want := filepath.FromSlash("/x/music/A/Best/03 - AC-DC- Why- [abcdefghijk]")
	if got != want {
		t.Fatalf("trackPath = %q, want %q", got, want)
	}
	if got := l.trackPath(nil, ytm.Song{VideoID: "abcdefghijk", Title: "Single"}); got != filepath.FromSlash("/x/music/Unknown Artist/Singles/Single [abcdefghijk]") {
		t.Fatalf("single path = %q", got)
	}
	if clean("..") != "untitled" || clean(" a\x01b ") != "ab" {
		t.Fatal("clean")
	}
	for in, want := range map[string]string{
		"CON": "_CON", "aux": "_aux", "Nul.Vol 2": "_Nul.Vol 2", "com1": "_com1", "LPT9 .x": "_LPT9 .x",
		"Console": "Console", "Auxiliary": "Auxiliary", "Vol. 2...": "Vol. 2", "../../x": "-..-x",
		strings.Repeat("a", 119) + ".b": strings.Repeat("a", 119),
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every name clean produces must be creatable as a folder and a file, on the
// OS running the test (CI runs it on Windows too).
func TestCleanNamesAreCreatable(t *testing.T) {
	dir := t.TempDir()
	for _, in := range []string{"CON", "aux", "Nul.Vol 2", "COM1", "Vol. 2...", "AC/DC: Why?", "שלום  ", "Ünï\\x", " . ", "a\tb"} {
		name := clean(in)
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Errorf("mkdir clean(%q)=%q: %v", in, name, err)
			continue
		}
		f, err := os.Create(filepath.Join(dir, name, name+" [abcdefghijk].m4a"))
		if err != nil {
			t.Errorf("create in clean(%q)=%q: %v", in, name, err)
			continue
		}
		f.Close()
	}
}
