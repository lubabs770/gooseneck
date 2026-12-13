package library

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lubabs770/gooseneck/player/internal/store"
)

// fileID matches a downloaded file's name: "<NN - >Title [videoId].ext".
var fileID = regexp.MustCompile(`^(?:(\d+) - )?(.*) \[([A-Za-z0-9_-]{11})\]\.([A-Za-z0-9]+)$`)

// partial matches what yt-dlp leaves behind when a download is cut off.
var partial = regexp.MustCompile(`\.(part|ytdl)$|\.part-Frag\d+|\.temp\.[A-Za-z0-9]+$`)

// Reconcile makes the download records match the music folder: records whose
// file is gone are dropped (or follow the file, if it's elsewhere under the
// folder), files gooseneck saved but has no record of are recorded again, and
// leftovers of interrupted downloads older than an hour are deleted. It runs
// on start and whenever the Downloads page is opened, so files the user moved
// or deleted never show as downloaded, and downloads survive a lost database.
func (l *Lib) Reconcile() {
	root := l.Cfg.Downloads()
	onDisk := map[string]string{} // video id -> file
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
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
		if _, err := os.Stat(d.Path); err == nil {
			continue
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
