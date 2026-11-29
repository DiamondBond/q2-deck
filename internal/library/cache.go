// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/tags"
)

// The cache is what the last scan found, so the next reads only songs that changed and a start serves
// the same index the scan will build: library.cache in the app's folder, gzipped, a magic line, then
// per song its path, size, mtime and tags, then the folders' pictures and the playlists' text, as
// varint-prefixed strings and varints.

const cacheMagic = "q2-deck library 3\n" // 3: a repeated tag value is read once

// entry is a song as the cache keeps it.
type entry struct {
	file
	tags.Info
}

// snapshot is what an index is built from.
type snapshot struct {
	entries   []entry
	covers    map[string]string
	playlists []playlistFile
}

func writeCache(path string, s snapshot) error {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	w := bufio.NewWriter(zw)
	w.WriteString(cacheMagic)
	var tmp [binary.MaxVarintLen64]byte
	num := func(n int64) { w.Write(tmp[:binary.PutVarint(tmp[:], n)]) }
	str := func(s string) { num(int64(len(s))); w.WriteString(s) }
	num(int64(len(s.entries)))
	for _, e := range s.entries {
		str(e.rel)
		num(e.size)
		num(e.mtime)
		for _, s := range []string{e.Title, e.Artist, e.Album, e.AlbumArtist, e.Genre, e.Codec} {
			str(s)
		}
		for _, n := range []int{e.Track, e.Disc, e.Year, e.DurationMs, e.SampleRate, e.Bits, e.Channels, e.Kbps} {
			num(int64(n))
		}
		art := int64(0)
		if e.HasArt {
			art = 1
		}
		num(art)
	}
	num(int64(len(s.covers)))
	for dir, f := range s.covers {
		str(dir)
		str(f)
	}
	num(int64(len(s.playlists)))
	for _, p := range s.playlists {
		str(p.rel)
		str(p.text)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return q2.WriteFile(path, buf.Bytes())
}

var errCache = errors.New("library: bad cache")

func readCache(path string) (snapshot, error) {
	var s snapshot
	f, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(bufio.NewReader(f))
	if err != nil {
		return s, err
	}
	r := bufio.NewReader(zr)
	magic := make([]byte, len(cacheMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != cacheMagic {
		return s, errCache
	}
	var bad error
	num := func() int64 {
		n, err := binary.ReadVarint(r)
		if err != nil && bad == nil {
			bad = errCache
		}
		return n
	}
	str := func() string {
		n := num()
		if n < 0 || n > maxPlaylistBytes {
			bad = errCache
			return ""
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			bad = errCache
		}
		return string(b)
	}
	count := num()
	if count < 0 || count > 1<<22 {
		return s, errCache
	}
	out := make([]entry, 0, min(count, 1<<16))
	for i := int64(0); i < count && bad == nil; i++ {
		var e entry
		e.rel, e.size, e.mtime = str(), num(), num()
		for _, p := range []*string{&e.Title, &e.Artist, &e.Album, &e.AlbumArtist, &e.Genre, &e.Codec} {
			*p = str()
		}
		for _, p := range []*int{&e.Track, &e.Disc, &e.Year, &e.DurationMs, &e.SampleRate, &e.Bits, &e.Channels, &e.Kbps} {
			*p = int(num())
		}
		e.HasArt = num() == 1
		out = append(out, e)
	}
	s.entries = out
	s.covers = map[string]string{}
	for n := num(); n > 0 && bad == nil; n-- {
		dir := str()
		s.covers[dir] = str()
	}
	for n := num(); n > 0 && bad == nil; n-- {
		s.playlists = append(s.playlists, playlistFile{rel: str(), text: str()})
	}
	if bad != nil {
		return snapshot{}, bad
	}
	return s, nil
}
