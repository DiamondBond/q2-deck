// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"hash/fnv"
	"strconv"
)

// The index as /api/library serves it (docs/api.md), built once per index and kept gzipped.

type jsonArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type jsonAlbum struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	Year     int    `json:"year"`
	Genre    string `json:"genre"`
	Art      bool   `json:"art"`
}

type jsonTrack struct {
	ID     string `json:"id"`
	Title  string `json:"t"`
	Artist string `json:"a"`
	Album  int    `json:"al"`
	No     int    `json:"n"`
	Disc   int    `json:"d"`
	Ms     int    `json:"ms"`
	Year   int    `json:"y"`
	Genre  string `json:"g"`
	Path   string `json:"p"`
	// the audio format, as /api/events' track.format, for an app that shows it away from Deck
	Codec string `json:"c,omitempty"`
	Rate  int    `json:"sr,omitempty"`
	Bits  int    `json:"b,omitempty"`
	Kbps  int    `json:"k,omitempty"`
}

// encode builds GZ and ETag: the ETag is a hash of the JSON without itself, then written into it.
func (x *Index) encode() {
	body := struct {
		Artists []jsonArtist `json:"artists"`
		Albums  []jsonAlbum  `json:"albums"`
		Tracks  []jsonTrack  `json:"tracks"`
	}{make([]jsonArtist, len(x.Artists)), make([]jsonAlbum, len(x.Albums)), make([]jsonTrack, len(x.Tracks))}
	for i, a := range x.Artists {
		body.Artists[i] = jsonArtist{a.ID, a.Name}
	}
	for i := range x.Albums {
		a := &x.Albums[i]
		body.Albums[i] = jsonAlbum{a.ID, a.Title, a.Artist, a.ArtistID, a.Year, a.Genre, a.Art()}
	}
	for i := range x.Tracks {
		t := &x.Tracks[i]
		artist := t.Artist
		if artist == "" {
			artist = x.Albums[t.AlbumIndex].Artist
		}
		body.Tracks[i] = jsonTrack{t.ID, t.Title, artist, t.AlbumIndex, t.No, t.Disc, t.Ms, t.Year, t.Genre, t.Path,
			t.Codec, t.SampleRate, t.Bits, t.Kbps}
	}
	var raw bytes.Buffer
	json.NewEncoder(&raw).Encode(body)
	h := fnv.New64a()
	h.Write(raw.Bytes())
	x.ETag = `"` + strconv.FormatUint(h.Sum64(), 36) + `"`
	tag, _ := json.Marshal(x.ETag)

	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.DefaultCompression)
	zw.Write([]byte(`{"etag":`))
	zw.Write(tag)
	zw.Write([]byte(","))
	zw.Write(raw.Bytes()[1:]) // past the body's own {
	zw.Close()
	x.GZ = gz.Bytes()
}
