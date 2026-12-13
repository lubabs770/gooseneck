package library

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/lubabs770/gooseneck/player/internal/store"
)

// fileID matches a downloaded song's name: "<NN - >Title [videoId].ext",
// for the audio formats yt-dlp saves (wav: tests).
var fileID = regexp.MustCompile(`(?i)^(?:(\d+) - )?(.*) \[([A-Za-z0-9_-]{11})\]\.(m4a|webm|opus|mp3|ogg|aac|flac|mka|wav)$`)

// partial matches what yt-dlp leaves behind when a gooseneck download is cut
// off: "... [videoId](.f140).m4a.part", ".ytdl", ".part-Frag3(.part)",
// "... [videoId].temp.m4a". Only names with an id: never other programs' files.
var partial = regexp.MustCompile(`\[[A-Za-z0-9_-]{11}\](\.f\d+)?\.(\w+\.(part|ytdl|part-Frag\d+(\.part)?)|temp\.\w+)$`)

var (
	diskMu     sync.Mutex // Reconcile vs RemoveDownloads (one music folder per process)
	reconciled time.Time  // last Reconcile, under diskMu
)

// Reconcile makes the download records match the music folder: records whose
// file is gone are dropped (or follow the file, if it's elsewhere under the
// folder), files gooseneck saved but has no record of are recorded again, and
// leftovers of interrupted downloads older than an hour are deleted. It runs
// on start and whenever the Downloads page is opened, so files the user moved
// or deleted never show as downloaded, and downloads survive a lost database.
//
// The Downloads page calls it on every load; within every seconds of the last
// run it does nothing. If the folder isn't there at all (a drive not
// plugged in yet), nothing is touched.
func (l *Lib) Reconcile(root string, every time.Duration) {
	diskMu.Lock()
	defer diskMu.Unlock()
	if time.Since(reconciled) < every {
		return
	}
	reconciled = time.Now()
	real, err := filepath.EvalSymlinks(root) // WalkDir doesn't follow a symlinked root
	if err != nil {
		return // not there: don't call every song gone
	}
	onDisk := map[string]string{} // video id -> file, under root as configured
	_ = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if rel, err := filepath.Rel(real, p); err == nil {
			p = filepath.Join(root, rel)
		}
		name := d.Name()
		if partial.MatchString(name) {
			if fi, err := d.Info(); err == nil && time.Since(fi.ModTime()) > time.Hour {
				if os.Remove(p) == nil {
					log.Printf("downloads: removed leftover %s", p)
				}
			}
			return nil
		}
		if m := fileID.FindStringSubmatch(name); m != nil {
			onDisk[m[3]] = p
		}
		return nil
	})

	recorded, err := l.DB.Downloads()
	if err != nil {
		log.Printf("downloads: %v", err)
		return
	}
	known := map[string]bool{}
	for _, d := range recorded {
		known[d.VideoID] = true
		if _, err := os.Stat(d.Path); !errors.Is(err, fs.ErrNotExist) {
			continue // there, or can't tell (permissions, a drive hiccup): keep
		}
		if p, ok := onDisk[d.VideoID]; ok {
			log.Printf("downloads: %s moved to %s", d.VideoID, p)
			l.record(d.VideoID, p)
		} else {
			log.Printf("downloads: %s is gone from disk", d.VideoID)
			_ = l.DB.RemoveDownload(d.VideoID)
		}
	}
	for id, p := range onDisk {
		if known[id] {
			continue
		}
		log.Printf("downloads: found %s on disk", p)
		if _, ok := l.DB.Track(id); !ok {
			_ = l.DB.PutTracks([]store.Track{metaFromPath(root, id, p)})
		}
		l.record(id, p)
	}
}

func (l *Lib) record(id, p string) {
	var size int64
	if fi, err := os.Stat(p); err == nil {
		size = fi.Size()
	}
	_ = l.DB.PutDownload(id, p, size)
}

// metaFromPath reads Artist\Album\NN - Title [id].ext back into metadata, for
// files whose database record was lost.
func metaFromPath(root, id, p string) store.Track {
	t := store.Track{VideoID: id}
	if m := fileID.FindStringSubmatch(filepath.Base(p)); m != nil {
		t.Title = m[2]
	}
	rel, err := filepath.Rel(root, filepath.Dir(p))
	if err == nil {
		parts := strings.Split(rel, string(filepath.Separator))
		if len(parts) >= 1 && parts[0] != "." {
			t.Artist = parts[0]
		}
		if len(parts) >= 2 && parts[1] != "Singles" {
			t.Album = parts[1]
		}
	}
	return t
}
