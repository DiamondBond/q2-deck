// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/DiamondBond/q2-deck/internal/art"
	"github.com/DiamondBond/q2-deck/internal/library"
)

// thumbWait is how long a request waits for its thumbnail before the original serves instead.
const thumbWait = 10 * time.Second

// albumSource is an album's picture: its folder's, else its first song's own.
func (w *web) albumSource(x *library.Index, al *library.Album) (art.Source, bool) {
	switch {
	case al.Cover != "":
		return art.Source{File: w.local(al.Cover)}, true
	case al.ArtTrack >= 0:
		return art.Source{Song: w.local(x.Tracks[al.ArtTrack].Path)}, true
	}
	return art.Source{}, false
}

func (w *web) albumArt(rw http.ResponseWriter, r *http.Request) {
	x := w.a.lib.Index()
	al, ok := x.Album(r.PathValue("id"))
	if !ok {
		refuse(rw, http.StatusNotFound, "That album isn't in the library")
		return
	}
	src, ok := w.albumSource(x, al)
	w.picture(rw, r, "a"+al.ID, src, ok)
}

// trackArt is a song's own picture, else its album's.
func (w *web) trackArt(rw http.ResponseWriter, r *http.Request) {
	x := w.a.lib.Index()
	t, ok := x.Track(r.PathValue("id"))
	if !ok {
		refuse(rw, http.StatusNotFound, "That song isn't in the library")
		return
	}
	if t.HasArt {
		w.picture(rw, r, "t"+t.ID, art.Source{Song: w.local(t.Path)}, true)
		return
	}
	al := x.AlbumOf(t)
	src, ok := w.albumSource(x, al)
	w.picture(rw, r, "a"+al.ID, src, ok)
}

// folderArt is a folder's picture, else that of its first song with one.
func (w *web) folderArt(rw http.ResponseWriter, r *http.Request) {
	rel, ok := cleanRel(r.URL.Query().Get("path"))
	x := w.a.lib.Index()
	f, found := x.Folder(rel)
	if !ok || !found {
		refuse(rw, http.StatusNotFound, "There's no music in that folder")
		return
	}
	var src art.Source
	switch {
	case f.Cover != "":
		src.File = w.local(f.Cover)
	case f.ArtTrack >= 0:
		src.Song = w.local(x.Tracks[f.ArtTrack].Path)
	}
	h := fnv.New64a()
	h.Write([]byte(rel))
	w.picture(rw, r, fmt.Sprintf("f%x", h.Sum64()), src, src != art.Source{})
}

// picture serves src, the original or ?s= a thumbnail, named name in the cache. With ?v= (the page's
// note of the library's version) the answer may be kept for good: a change gives another URL.
func (w *web) picture(rw http.ResponseWriter, r *http.Request, name string, src art.Source, ok bool) {
	size := 0
	if s := r.URL.Query().Get("s"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !slices.Contains(art.Sizes, n) {
			refuse(rw, http.StatusBadRequest, "s is 96, 192, 384 or 768")
			return
		}
		size = n
	}
	if !ok {
		refuse(rw, http.StatusNotFound, "There's no picture")
		return
	}
	etag, err := src.ETag(size)
	if err != nil {
		refuse(rw, http.StatusNotFound, "There's no picture")
		return
	}
	h := rw.Header()
	cache := "no-cache"
	if r.URL.Query().Get("v") != "" {
		cache = "private, max-age=31536000, immutable"
	}
	if m := r.Header.Get("If-None-Match"); m != "" && etagMatch(m, etag) {
		h.Set("ETag", etag)
		h.Set("Cache-Control", cache)
		rw.WriteHeader(http.StatusNotModified)
		return
	}
	if size > 0 {
		path, err := w.a.art.Thumb(name, src, size, thumbWait)
		if err == nil {
			if f, err := os.Open(path); err == nil {
				defer f.Close()
				h.Set("Content-Type", "image/jpeg")
				h.Set("ETag", etag)
				h.Set("Cache-Control", cache)
				http.ServeContent(rw, r, "", time.Time{}, f)
				return
			}
		}
		if errors.Is(err, art.ErrNone) {
			refuse(rw, http.StatusNotFound, "There's no picture")
			return
		}
		cache = "no-cache" // the original stands in for the thumbnail this time: not to keep
		etag = ""
	}
	b, mime, err := art.Original(src)
	if err != nil {
		refuse(rw, http.StatusNotFound, "There's no picture")
		return
	}
	h.Set("Content-Type", mime)
	h.Set("Cache-Control", cache)
	if etag != "" {
		h.Set("ETag", etag)
	}
	h.Set("Content-Length", strconv.Itoa(len(b)))
	rw.Write(b)
}
