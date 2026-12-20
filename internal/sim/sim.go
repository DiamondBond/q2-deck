// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package sim is a stand-in for Q2 Pod's player on a computer: it writes the caps, state and queue
// files in a /tmp folder of its own as docs/firmware.md says the firmware does, answers the app's
// requests, and "plays" the library's songs on a real clock, so the page can be built and tried
// without a Q2.
package sim

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
)

// Song is a song the simulator can queue.
type Song struct {
	Path                                     string // from the card's root
	Title, Artist, Album, AlbumArtist, Genre string
	Track, Disc, Ms                          int
}

// Library is where the simulator finds songs: by path, and the albums, in order, each its songs.
type Library interface {
	Song(rel string) (Song, bool)
	Albums() [][]Song
}

// Caps are the words the simulator's firmware lists.
const Caps = "playlist progress pages window library sections art urls sort field more fav fieldtext wake eq screen volume playkept player input switch wifi wifihold bt"

const defaultMs = 180000 // a song whose length isn't known

// Sim is the simulated firmware.
type Sim struct {
	// Accent is the Q2's accent colour the simulator reports, "rrggbb"; "" reports none, as older
	// firmware does. Set it before Run.
	Accent string
	// EQ and EQDone are the live EQ's request and answer files (EQ Studio's studio.Bridge): the
	// simulator answers there too. Set them before Run; "" answers none.
	EQ, EQDone string

	files player.Files
	lib   Library

	mu       sync.Mutex
	queue    []Song
	order    []int // queue indices in play order (shuffled, or in turn)
	at       int   // where pos is in order
	status   string
	posMs    int       // the position when started, or as paused
	started  time.Time // when playing began from posMs
	volume   int
	shuffle  int
	repeat   int
	hearts   map[string]bool
	mixes    []standInMix // the Mixtape stand-in's Recent Mixes (mixtape.go)
	lastSeq  string
	written  string // the state file's text as last written
	queueFor string // the queue hash the queue file was last written for
	rnd      *rand.Rand
	ui       ui
	eqSeq    string // the live EQ's request last answered
	eqMode   string // what plays: off or peq
	eqPreset string // the PEQ, as preset text
}

// New is a simulator writing files; lib gives it songs.
func New(files player.Files, lib Library) *Sim {
	return &Sim{files: files, lib: lib, status: "stopped", volume: 40, hearts: map[string]bool{},
		rnd:    rand.New(rand.NewSource(time.Now().UnixNano())),
		eqMode: "peq", eqPreset: "Filter 1: ON LSC Fc 105 Hz Gain 3 dB Q 0.7\nFilter 2: ON PK Fc 2500 Hz Gain -2 dB Q 1.41\n"}
}

// Run plays until stop closes, then removes its files, as the firmware does once no player app runs.
func (s *Sim) Run(stop <-chan struct{}) {
	q2.WriteFile(s.files.Caps, []byte(Caps+"\n"))
	t := time.NewTicker(30 * time.Millisecond)
	defer t.Stop()
	for n := 0; ; n++ {
		select {
		case <-stop:
			os.Remove(s.files.State)
			os.Remove(s.files.Queue)
			return
		case <-t.C:
		}
		answered := s.request()
		s.eqRequest()
		if answered || n%3 == 0 {
			s.tick()
		}
	}
}

// pos is the queue index playing, -1 for none.
func (s *Sim) pos() int {
	if s.at < 0 || s.at >= len(s.order) {
		return -1
	}
	return s.order[s.at]
}

func (s *Sim) song() (Song, bool) {
	if p := s.pos(); p >= 0 {
		return s.queue[p], true
	}
	return Song{}, false
}

func lengthOf(x Song) int {
	if x.Ms > 0 {
		return x.Ms
	}
	return defaultMs
}

// elapsed is the position now.
func (s *Sim) elapsed() int {
	if s.status == "playing" {
		return s.posMs + int(time.Since(s.started).Milliseconds())
	}
	return s.posMs
}

// tick moves on at a song's end, starts a first queue once the library has one, and writes the files.
func (s *Sim) tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 { // the album in the middle of the library, once it has songs
		if albums := s.lib.Albums(); len(albums) > 0 {
			s.setQueue(albums[len(albums)/2], 0)
			s.status = "paused"
		}
	}
	s.screenOn(time.Now())
	if cur, ok := s.song(); ok && s.status == "playing" && s.elapsed() >= lengthOf(cur) {
		s.ended()
	}
	s.write()
}

// ended goes on after a song played to its end, as Repeat says.
func (s *Sim) ended() {
	switch s.repeat {
	case 3: // Repeat Song
		s.startAt(s.at, 0, true)
	case 0: // One Song
		s.status, s.posMs = "stopped", 0
	default:
		if s.at+1 < len(s.order) {
			s.startAt(s.at+1, 0, true)
		} else if s.repeat >= 4 {
			s.startAt(0, 0, true)
		} else {
			s.status, s.posMs = "stopped", 0
		}
	}
}

// startAt makes order[at] the song, at ms, playing or paused.
func (s *Sim) startAt(at, ms int, playing bool) {
	s.at, s.posMs = at, ms
	if playing {
		s.status, s.started = "playing", time.Now()
	} else if s.status == "playing" || s.status == "stopped" {
		s.status = "paused"
	}
}

// setQueue makes songs the queue, from index first, and orders it as Shuffle says.
func (s *Sim) setQueue(songs []Song, first int) {
	s.queue = songs
	s.reorder(first)
}

// reorder orders the queue: in turn, or shuffled with first at the front.
func (s *Sim) reorder(first int) {
	s.order = make([]int, len(s.queue))
	for i := range s.order {
		s.order[i] = i
	}
	s.at = first
	if s.shuffle != 0 && len(s.order) > 1 {
		s.rnd.Shuffle(len(s.order), func(i, j int) { s.order[i], s.order[j] = s.order[j], s.order[i] })
		for i, q := range s.order {
			if q == first {
				s.order[0], s.order[i] = s.order[i], s.order[0]
				break
			}
		}
		s.at = 0
	}
}

func (s *Sim) hash() string {
	h := fnv.New32a()
	for _, x := range s.queue {
		h.Write([]byte(x.Path + "\n"))
	}
	return fmt.Sprintf("%08x", h.Sum32())
}

// write writes the state file when its text changed, and the queue file when the queue did.
func (s *Sim) write() {
	hash := s.hash()
	if hash != s.queueFor {
		var b strings.Builder
		b.WriteString(hash + "\n")
		for _, x := range s.queue {
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%d\t0\t0\n", player.Abs(x.Path), clean(x.Title), clean(x.Artist),
				clean(x.Album), clean(x.AlbumArtist), x.Track)
		}
		if q2.WriteFile(s.files.Queue, []byte(b.String())) == nil {
			s.queueFor = hash
		}
	}
	text := s.stateText(hash)
	if text != s.written && q2.WriteFile(s.files.State, []byte(text)) == nil {
		s.written = text
	}
}

func clean(v string) string { return strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(v) }

func (s *Sim) stateText(hash string) string {
	cur, ok := s.song()
	sec, length, path := -1, -1, ""
	if ok {
		sec, length, path = s.elapsed()/1000, lengthOf(cur)/1000, player.Abs(cur.Path)
	}
	heart := 0
	if ok && s.hearts[cur.Path] {
		heart = 1
	}
	var upnext []string
	if s.shuffle != 0 {
		for i := s.at + 1; i < len(s.order) && len(upnext) < 50; i++ {
			upnext = append(upnext, strconv.Itoa(s.order[i]))
		}
	}
	kv := [][2]string{
		{"status", s.status}, {"owner", "player"}, {"kind", "f001"}, {"path", path},
		{"title", cur.Title}, {"artist", cur.Artist}, {"album", cur.Album}, {"albumartist", cur.AlbumArtist},
		{"genre", cur.Genre}, {"track", strconv.Itoa(cur.Track)}, {"disc", strconv.Itoa(cur.Disc)},
		{"cuestart", "0"}, {"cueend", "0"}, {"sec", strconv.Itoa(sec)}, {"len", strconv.Itoa(length)},
		{"volume", strconv.Itoa(s.volume)}, {"maxvolume", "100"}, {"output", "jack"},
		{"shuffle", strconv.Itoa(s.shuffle)}, {"repeat", strconv.Itoa(s.repeat)}, {"group", "0"},
		{"heart", strconv.Itoa(heart)}, {"pos", strconv.Itoa(max(s.pos(), 0))},
		{"count", strconv.Itoa(len(s.queue))}, {"queue", hash}, {"upnext", strings.Join(upnext, ",")},
	}
	screen := "on"
	if s.ui.dark {
		screen = "off"
	}
	kv = append(kv, [2]string{"screen", screen})
	if s.Accent != "" {
		kv = append(kv, [2]string{"accent", s.Accent})
	}
	var b strings.Builder
	for _, p := range kv {
		b.WriteString(p[0] + "=" + clean(p[1]) + "\n")
	}
	return b.String()
}
