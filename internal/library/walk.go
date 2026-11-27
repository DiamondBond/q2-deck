// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DiamondBond/q2-deck/internal/tags"
)

const (
	maxDepth         = 16 // folders deeper than this aren't looked in
	maxPlaylistDepth = 8
)

// skipDirs are folders on the card that hold no music of the user's: the firmware's and the
// computer's own (lower case). Folders whose names start with a dot (card apps') are skipped too.
var skipDirs = map[string]bool{
	"system volume information": true, "lost.dir": true, "q2pod": true, "eq": true,
}

// playlistOnly are folders read for playlists alone: the Q2's own playlists live there.
var playlistOnly = map[string]bool{"_explaylist_data": true}

// file is a file found on the card: its path from the card's root, size and modification time.
type file struct {
	rel   string
	size  int64
	mtime int64 // ns
}

// walked is what a walk of the card found.
type walked struct {
	audio     []file
	playlists []file
	covers    map[string]string // a folder's picture, by the folder's path ("" the root)
}

// coverNames are the pictures taken for a folder's art, best first; any other picture comes after.
var coverNames = []string{"cover", "folder", "front", "album"}

// walk lists the card's songs, playlists and folder pictures. stop is checked between folders.
func walk(root string, stop func() bool) (walked, error) {
	w := walked{covers: map[string]string{}}
	if _, err := os.Stat(root); err != nil {
		return w, err
	}
	var visit func(rel string, depth int, music bool)
	visit = func(rel string, depth int, music bool) {
		if stop() {
			return
		}
		des, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return
		}
		best, bestRank := "", len(coverNames)+1
		for _, d := range des {
			name := d.Name()
			if name == "" || name[0] == '.' || name[0] == '$' {
				continue
			}
			child := path.Join(rel, name)
			lower := strings.ToLower(name)
			if d.IsDir() {
				if depth < maxDepth && !skipDirs[lower] {
					visit(child, depth+1, music && !playlistOnly[lower])
				}
				continue
			}
			if !d.Type().IsRegular() {
				continue
			}
			ext := path.Ext(lower)
			switch {
			case ext == ".m3u" || ext == ".m3u8":
				if depth <= maxPlaylistDepth {
					if f, ok := stat(d, child); ok {
						w.playlists = append(w.playlists, f)
					}
				}
			case !music:
			case tags.IsAudio(name):
				if f, ok := stat(d, child); ok {
					w.audio = append(w.audio, f)
				}
			case ext == ".jpg" || ext == ".jpeg" || ext == ".png":
				if r := coverRank(strings.TrimSuffix(lower, ext)); r < bestRank || r == bestRank && name < best {
					best, bestRank = name, r
				}
			}
		}
		if best != "" {
			w.covers[rel] = path.Join(rel, best)
		}
	}
	visit("", 0, true)
	sort.Slice(w.audio, func(i, j int) bool { return w.audio[i].rel < w.audio[j].rel })
	return w, nil
}

func coverRank(base string) int {
	for i, n := range coverNames {
		if base == n {
			return i
		}
	}
	return len(coverNames)
}

func stat(d os.DirEntry, rel string) (file, bool) {
	info, err := d.Info()
	if err != nil {
		return file{}, false
	}
	return file{rel: rel, size: info.Size(), mtime: info.ModTime().UnixNano()}, true
}
