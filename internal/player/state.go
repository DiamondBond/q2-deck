// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package player is Deck's side of Q2 Pod's player interface (docs/firmware.md): it follows the
// firmware's state and queue files in /tmp and sends it requests, one at a time.
package player

import (
	"strconv"
	"strings"
)

// CardRoot is the card's mount point as the firmware writes paths.
const CardRoot = "/mnt/mmc"

// Rel is a firmware path as a path from the card's root; false for one not on the card.
func Rel(p string) (string, bool) {
	rel, ok := strings.CutPrefix(p, CardRoot+"/")
	if !ok || rel == "" {
		return "", false
	}
	return rel, true
}

// Abs is a path from the card's root as the firmware names it.
func Abs(rel string) string { return CardRoot + "/" + rel }

// State is /tmp/q2-player, parsed.
type State struct {
	Status, Owner, Kind, Path                string
	Title, Artist, Album, AlbumArtist, Genre string
	Track, Disc, CueStart, CueEnd            int
	Sec, Len                                 int // -1 unknown
	Volume, MaxVolume                        int
	Output                                   string
	Shuffle, Repeat, Group                   int
	Heart                                    bool
	Pos, Count                               int
	Queue                                    string // the queue's hash
	UpNext                                   []int
	Accent                                   string // the Q2's accent colour, "rrggbb"; "" when not given
	Screen                                   string // "on", "off", or "" from firmware without input
}

// ParseState reads the state file's key=value lines; keys it doesn't know are skipped.
func ParseState(text string) State {
	s := State{Sec: -1, Len: -1}
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimRight(line, "\r"), "=")
		if !ok {
			continue
		}
		num := func() int {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return 0
			}
			return n
		}
		switch k {
		case "status":
			s.Status = v
		case "owner":
			s.Owner = v
		case "kind":
			s.Kind = v
		case "path":
			s.Path = v
		case "title":
			s.Title = v
		case "artist":
			s.Artist = v
		case "album":
			s.Album = v
		case "albumartist":
			s.AlbumArtist = v
		case "genre":
			s.Genre = v
		case "track":
			s.Track = num()
		case "disc":
			s.Disc = num()
		case "cuestart":
			s.CueStart = num()
		case "cueend":
			s.CueEnd = num()
		case "sec":
			if s.Sec = num(); strings.TrimSpace(v) == "" {
				s.Sec = -1
			}
		case "len":
			if s.Len = num(); strings.TrimSpace(v) == "" {
				s.Len = -1
			}
		case "volume":
			s.Volume = num()
		case "maxvolume":
			s.MaxVolume = num()
		case "output":
			s.Output = v
		case "shuffle":
			s.Shuffle = num()
		case "repeat":
			s.Repeat = num()
		case "group":
			s.Group = num()
		case "heart":
			s.Heart = num() == 1
		case "pos":
			s.Pos = num()
		case "count":
			s.Count = num()
		case "queue":
			s.Queue = v
		case "screen":
			s.Screen = v
		case "accent":
			s.Accent, _ = Accent(v)
		case "upnext":
			for _, f := range strings.Split(v, ",") {
				if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && n >= 0 {
					s.UpNext = append(s.UpNext, n)
				}
			}
		}
	}
	return s
}

// Accent reads a colour as the firmware writes it, six hex digits (a # before them, a name after
// them and any case taken), as lower-case "rrggbb"; false for anything else.
func Accent(v string) (string, bool) {
	f := strings.Fields(v)
	if len(f) == 0 {
		return "", false
	}
	c := strings.ToLower(strings.TrimPrefix(f[0], "#"))
	if len(c) != 6 || strings.Trim(c, "0123456789abcdef") != "" {
		return "", false
	}
	return c, true
}

// Item is a record in the queue.
type Item struct {
	Path, Title, Artist, Album, AlbumArtist string
	Track, CueStart, CueEnd                 int
}

// Queue is /tmp/q2-player.queue, parsed.
type Queue struct {
	Hash  string
	Items []Item
	Total int // the queue's size: more than len(Items) when the file was cut at 5000
}

// ParseQueue reads the queue file: the hash, then a tab-separated record a line, and maybe a last
// line "more\t<count>".
func ParseQueue(text string) Queue {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	q := Queue{Hash: strings.TrimSpace(lines[0])}
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) == 2 && f[0] == "more" {
			q.Total, _ = strconv.Atoi(f[1])
			continue
		}
		for len(f) < 8 {
			f = append(f, "")
		}
		n := func(s string) int { v, _ := strconv.Atoi(s); return v }
		q.Items = append(q.Items, Item{Path: f[0], Title: f[1], Artist: f[2], Album: f[3], AlbumArtist: f[4],
			Track: n(f[5]), CueStart: n(f[6]), CueEnd: n(f[7])})
	}
	if q.Total < len(q.Items) {
		q.Total = len(q.Items)
	}
	return q
}
