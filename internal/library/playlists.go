// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxPlaylistBytes = 1 << 20
	maxPlaylistLines = 10000
)

// playlistFile is an .m3u's path from the card's root and its text.
type playlistFile struct {
	rel  string
	text string
}

// readPlaylistFiles reads each playlist's text, at most maxPlaylistBytes of it.
func readPlaylistFiles(root string, files []file) []playlistFile {
	out := make([]playlistFile, 0, len(files))
	for _, f := range files {
		fh, err := os.Open(filepath.Join(root, filepath.FromSlash(f.rel)))
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(fh, maxPlaylistBytes))
		fh.Close()
		if err == nil {
			out = append(out, playlistFile{rel: f.rel, text: string(b)})
		}
	}
	return out
}

// cardPrefix is the card's mount point on the Q2, as a playlist made there names songs.
const cardPrefix = "/mnt/mmc/"

// entryPath is a playlist line as a path from the card's root: the Q2's /mnt/mmc paths, paths from
// the card's root (a leading / or a Windows drive), and paths relative to the playlist's folder,
// with \ as /. false for a line that leaves the card or is a URL.
func entryPath(dir, line string) (string, bool) {
	p := strings.ReplaceAll(line, `\`, "/")
	if strings.Contains(p, "://") {
		return "", false
	}
	switch {
	case strings.HasPrefix(p, cardPrefix):
		p = p[len(cardPrefix):]
	case strings.HasPrefix(p, "/"):
		p = p[1:]
	case len(p) > 2 && p[1] == ':' && p[2] == '/': // C:/Music/…
		p = p[3:]
	default:
		p = path.Join(dir, p)
	}
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		return "", false
	}
	return p, true
}

// readPlaylists resolves each playlist's lines to the library's songs; a line no song matches is left out.
func (x *Index) readPlaylists(files []playlistFile) {
	ids := newIDs(8)
	x.playlistBy = map[string]int{}
	for _, f := range files {
		text := strings.TrimPrefix(f.text, "\ufeff")
		dir := dirOf(f.rel)
		var tracks []int
		for n, line := range strings.Split(text, "\n") {
			if n >= maxPlaylistLines {
				break
			}
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' {
				continue
			}
			rel, ok := entryPath(dir, line)
			if !ok {
				continue
			}
			if t, ok := x.TrackAt(rel); ok {
				tracks = append(tracks, x.byPath[t.Path])
			}
		}
		base := path.Base(f.rel)
		x.Playlists = append(x.Playlists, Playlist{ID: ids.id(f.rel), Path: f.rel,
			Name: strings.TrimSuffix(base, path.Ext(base)), Tracks: tracks})
	}
	sort.SliceStable(x.Playlists, func(i, j int) bool {
		return strings.ToLower(x.Playlists[i].Name) < strings.ToLower(x.Playlists[j].Name)
	})
	for i := range x.Playlists {
		x.playlistBy[x.Playlists[i].ID] = i
	}
}
