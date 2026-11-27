// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/sim"
)

// The live state the page follows (docs/api.md, Live state), made from the firmware's state and the
// library, and published to the hub whenever either changes.

type playbackJSON struct {
	Status string `json:"status"`
	PosMs  int    `json:"posMs"`
	LenMs  int    `json:"lenMs"`
	Owner  string `json:"owner"`
}

type formatJSON struct {
	Codec      string `json:"codec"`
	SampleRate int    `json:"sampleRate"`
	Bits       int    `json:"bits"`
	Channels   int    `json:"channels"`
	Kbps       int    `json:"kbps"`
}

type trackJSON struct {
	ID          *string     `json:"id"`
	Path        string      `json:"path"`
	Title       string      `json:"title"`
	Artist      string      `json:"artist"`
	Album       string      `json:"album"`
	AlbumArtist string      `json:"albumArtist"`
	Genre       string      `json:"genre"`
	Track       int         `json:"track"`
	Disc        int         `json:"disc"`
	Year        int         `json:"year"`
	AlbumID     *string     `json:"albumId"`
	ArtistID    *string     `json:"artistId"`
	Art         *string     `json:"art"`
	Format      *formatJSON `json:"format"`
}

type volumeJSON struct {
	Level int `json:"level"`
	Max   int `json:"max"`
}

type modesJSON struct {
	Shuffle int `json:"shuffle"`
	Repeat  int `json:"repeat"`
	Group   int `json:"group"`
}

type queueJSON struct {
	Hash   string `json:"hash"`
	Pos    int    `json:"pos"`
	Count  int    `json:"count"`
	UpNext []int  `json:"upNext"`
}

// shownPlayback is the playback last published, and when: the page moves the position on by its own
// clock, so a new one is published only when it would show something else.
type shownPlayback struct {
	pb playbackJSON
	at time.Time
}

// keeps is whether the page, given s, still shows pb at now: the same status, length and owner, and
// a position within 1.5 s of where it has moved on to (exactly, while not playing).
func (s shownPlayback) keeps(pb playbackJSON, now time.Time) bool {
	if s.at.IsZero() || s.pb.Status != pb.Status || s.pb.LenMs != pb.LenMs || s.pb.Owner != pb.Owner {
		return false
	}
	if pb.Status != "playing" {
		return s.pb.PosMs == pb.PosMs
	}
	d := s.pb.PosMs + int(now.Sub(s.at).Milliseconds()) - pb.PosMs
	return d > -1500 && d < 1500
}

func ptr(s string) *string { return &s }

// playbackOf is the playback in snap at now.
func playbackOf(snap player.Snapshot, t *library.Track, now time.Time) playbackJSON {
	status := snap.Status
	if status == "" {
		status = "stopped"
	}
	pb := playbackJSON{Status: status, PosMs: snap.PosMs(now), Owner: snap.Owner}
	switch {
	case snap.CueEnd > snap.CueStart && snap.CueStart > 0:
		pb.LenMs = snap.CueEnd - snap.CueStart
	case snap.Len > 0:
		pb.LenMs = snap.Len * 1000
	case t != nil:
		pb.LenMs = t.Ms
	}
	if pb.LenMs > 0 && pb.PosMs > pb.LenMs {
		pb.PosMs = pb.LenMs
	}
	return pb
}

// playingTrack is the library's song for what plays, nil when it isn't in the library.
func playingTrack(snap player.Snapshot, x *library.Index) *library.Track {
	if rel, ok := player.Rel(snap.Path); ok {
		if t, ok := x.TrackAt(rel); ok {
			return t
		}
	}
	return nil
}

// trackOf is the song playing as the page shows it: the library's tags for a song in it (but a CUE
// track's, which are its sheet's), else the firmware's. nil when nothing is loaded.
func trackOf(snap player.Snapshot, t *library.Track, x *library.Index) *trackJSON {
	rel, _ := player.Rel(snap.Path)
	if rel == "" && snap.Title == "" {
		return nil
	}
	out := &trackJSON{Path: rel, Title: snap.Title, Artist: snap.Artist, Album: snap.Album,
		AlbumArtist: snap.AlbumArtist, Genre: snap.Genre, Track: snap.Track, Disc: snap.Disc}
	if t == nil {
		return out
	}
	al := x.AlbumOf(t)
	out.ID, out.AlbumID, out.ArtistID = ptr(t.ID), ptr(al.ID), ptr(al.ArtistID)
	out.Year = t.Year
	if al.Art() {
		out.Art = ptr("/api/art/album/" + al.ID)
	} else if t.HasArt {
		out.Art = ptr("/api/art/track/" + t.ID)
	}
	out.Format = &formatJSON{t.Codec, t.SampleRate, t.Bits, t.Channels, t.Kbps}
	if snap.CueStart == 0 && snap.CueEnd == 0 {
		out.Title, out.Artist, out.Album, out.Genre = t.Title, t.Artist, t.Album, t.Genre
		out.AlbumArtist, out.Track, out.Disc = t.AlbumArtist, t.No, t.Disc
		if out.Artist == "" {
			out.Artist = al.Artist
		}
		if out.AlbumArtist == "" {
			out.AlbumArtist = al.Artist
		}
	}
	return out
}

// accentOf is the Q2's accent as the page takes it, "#rrggbb", or nil when the firmware gives none
// (the page then draws in black and white).
func accentOf(snap player.Snapshot) *string {
	if snap.Accent == "" {
		return nil
	}
	return ptr("#" + snap.Accent)
}

// publish sets the live state from the firmware's and the library's. With the state file gone only
// connected changes: the rest stays the last known.
func (a *app) publish() {
	a.pub.Lock()
	defer a.pub.Unlock()
	snap, x, now := a.bridge.Snapshot(), a.lib.Index(), time.Now()
	connected := snap.Present && a.bridge.Capable()
	if !snap.Present && !a.shown.at.IsZero() {
		a.hub.Set(map[string]any{"connected": false})
		return
	}
	t := playingTrack(snap, x)
	pb := playbackOf(snap, t, now)
	if a.shown.keeps(pb, now) {
		pb = a.shown.pb
	} else {
		a.shown = shownPlayback{pb, now}
	}
	upNext := snap.UpNext
	if upNext == nil {
		upNext = []int{}
	}
	max := snap.MaxVolume
	if max <= 0 {
		max = 100
	}
	a.hub.Set(map[string]any{
		"connected": connected,
		"playback":  pb,
		"track":     trackOf(snap, t, x),
		"volume":    volumeJSON{snap.Volume, max},
		"output":    snap.Output,
		"modes":     modesJSON{snap.Shuffle, snap.Repeat, snap.Group},
		"heart":     snap.Heart,
		"queue":     queueJSON{snap.Queue, snap.Pos, snap.Count, upNext},
		"accent":    accentOf(snap),
	})
}

// playbackNow is the playback at this moment, for an event sent now.
func (a *app) playbackNow() playbackJSON {
	snap := a.bridge.Snapshot()
	return playbackOf(snap, playingTrack(snap, a.lib.Index()), time.Now())
}

// libraryJSON is the library's state as /api/info and the library event give it.
type libraryJSON struct {
	library.Progress
	Tracks  int    `json:"tracks"`
	Albums  int    `json:"albums"`
	Artists int    `json:"artists"`
	ETag    string `json:"etag"`
}

func (a *app) libraryState() libraryJSON {
	x := a.lib.Index()
	return libraryJSON{a.lib.Progress(), len(x.Tracks), len(x.Albums), len(x.Artists), x.ETag}
}

// libraryChanged tells the pages of a scan's progress or a new index, whose ids the state may now find.
func (a *app) libraryChanged() {
	a.hub.SetExtra("library", a.libraryState())
	a.publish()
}

// simLibrary lets the simulator find the library's songs.
type simLibrary struct {
	l *library.Library

	mu     sync.Mutex
	of     *library.Index // what albums was made from
	albums [][]sim.Song
}

func toSim(t *library.Track, x *library.Index) sim.Song {
	aa := t.AlbumArtist
	if aa == "" {
		aa = x.AlbumOf(t).Artist
	}
	return sim.Song{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, AlbumArtist: aa,
		Genre: t.Genre, Track: t.No, Disc: t.Disc, Ms: t.Ms}
}

func (s *simLibrary) Song(rel string) (sim.Song, bool) {
	x := s.l.Index()
	if t, ok := x.TrackAt(rel); ok {
		return toSim(t, x), true
	}
	return sim.Song{}, false
}

// Albums are the library's albums, each its songs in order, made again when the index is.
func (s *simLibrary) Albums() [][]sim.Song {
	x := s.l.Index()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.of == x {
		return s.albums
	}
	out := make([][]sim.Song, len(x.Albums))
	for a := range x.Albums {
		al := &x.Albums[a]
		out[a] = make([]sim.Song, len(al.Tracks))
		for i, ti := range al.Tracks {
			out[a][i] = toSim(&x.Tracks[ti], x)
		}
	}
	s.of, s.albums = x, out
	return out
}
