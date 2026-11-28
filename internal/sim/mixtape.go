// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package sim

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
)

// A stand-in for Mixtape's mix verb (q2-mixtape mix, its README's For other apps): answers shaped
// as its are, of songs drawn at random from the library, so Deck's Mixes can be tried on a
// computer. A save writes the playlist into the card's _explaylist_data, as Mixtape's does.

var mixNames = map[string]string{"shuffle": "Shuffle", "forgotten": "Forgotten Favourites",
	"never": "Never Played", "deep": "Deep Cuts", "lastfm": "Last.fm Similar Artists",
	"listenbrainz": "ListenBrainz Picks"}

type mixSong struct {
	ID     int    `json:"id"`
	Path   string `json:"path"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Sec    int    `json:"sec"`
	Plays  int    `json:"plays,omitempty"`
}

type standInMix struct {
	Key   string    `json:"key"`
	Name  string    `json:"name"`
	Said  string    `json:"said"`
	Songs []mixSong `json:"songs"`
	raw   string    // what it is made from, as a playlist's name has it
}

// Mixtape answers the verb's args (those after "mix"), for the card at card.
func (s *Sim) Mixtape(card string, args []string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []Song
	for _, al := range s.lib.Albums() {
		all = append(all, al...)
	}
	out := func(v any) []byte { b, _ := json.Marshal(v); return b }
	none := func(said string) []byte { return out(standInMix{Said: said, Songs: []mixSong{}}) }
	song := func(i int) mixSong {
		x := all[i]
		return mixSong{ID: i + 1, Path: player.Abs(x.Path), Title: x.Title, Artist: x.Artist, Sec: x.Ms / 1000}
	}
	pick := func(n int) []mixSong {
		songs := []mixSong{}
		for _, i := range s.rnd.Perm(len(all))[:min(n, len(all))] {
			songs = append(songs, song(i))
		}
		return songs
	}
	if len(all) == 0 {
		return none("No Library yet: run Update Library")
	}
	if len(args) == 0 {
		recent := []map[string]string{}
		for i, m := range s.mixes {
			recent = append(recent, map[string]string{"name": m.Name, "key": fmt.Sprintf("recent %d", i),
				"sub": fmt.Sprintf("%d songs · %s", len(m.Songs), time.Now().Format("2006-01-02"))})
		}
		i := s.rnd.Intn(len(all))
		return out(map[string]any{"today": map[string]string{"name": "Your mix for " + time.Now().Weekday().String(),
			"sub": "Like " + all[i].Artist, "key": fmt.Sprintf("artist %08x", i+1)},
			"recent": recent, "lastfm": true, "listenbrainz": true, "heard": len(all), "songs": len(all)})
	}
	if args[0] == "played" {
		songs := pick(20)
		for i := range songs {
			songs[i].Plays = 20 - i
		}
		return out(standInMix{Key: "played", Name: "Most Played", Songs: songs})
	}
	m := standInMix{Key: args[0], Name: mixNames[args[0]], raw: mixNames[args[0]]}
	rest := args[1:]
	if len(rest) > 0 && (args[0] == "song" || args[0] == "album" || args[0] == "artist" || args[0] == "recent") {
		arg := rest[0]
		rest = rest[1:]
		if args[0] == "recent" {
			if n, _ := strconv.Atoi(arg); n < len(s.mixes) {
				return out(s.mixes[n])
			}
			return none("That mix has left Recent Mixes")
		}
		i := -1
		if rel, ok := player.Rel(arg); ok {
			for j := range all {
				if all[j].Path == rel {
					i = j
				}
			}
		} else if n, err := strconv.ParseUint(arg, 16, 32); err == nil {
			i = int(n) - 1
		}
		if i < 0 || i >= len(all) {
			return none("That song isn't in the Library now")
		}
		m.Key = fmt.Sprintf("%s %08x", args[0], i+1)
		m.raw = map[string]string{"song": all[i].Title, "album": all[i].Album, "artist": all[i].Artist}[args[0]]
		m.Name = m.raw + " and friends"
	}
	if m.Name == "" {
		return none("Mixtape doesn't know this mix")
	}
	m.Songs = pick(12)
	switch {
	case len(rest) == 0: // made: Recent Mixes' first
		s.mixes = append([]standInMix{m}, s.mixes[:min(len(s.mixes), 4)]...)
	case rest[0] == "save":
		date := time.Now().Format("2006-01-02")
		name := strings.Map(func(r rune) rune {
			if strings.ContainsRune(`/\:*?"<>|`, r) {
				return '-'
			}
			return r
		}, m.raw) + " Mixtape " + date
		text := "\ufeff" // UTF-8, as Mixtape writes it
		for _, id := range rest[1:] {
			if n, _ := strconv.Atoi(id); n >= 1 && n <= len(all) {
				text += player.Abs(all[n-1].Path) + "\n"
			}
		}
		dir := filepath.Join(card, "_explaylist_data")
		os.MkdirAll(dir, 0o755)
		if q2.WriteFile(filepath.Join(dir, name+".m3u"), []byte(text)) != nil {
			return out(map[string]any{"saved": false, "said": "Can't write to the card"})
		}
		return out(map[string]any{"saved": true, "said": "“" + name + "” joins Playlists once nothing plays and you've left the Library"})
	}
	return out(m)
}
