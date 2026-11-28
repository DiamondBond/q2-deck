// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package sim

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
)

// The firmware's errors (docs/firmware.md).
var (
	errNothing  = errors.New("Nothing is playing")
	errNoSong   = errors.New("No such song in the queue")
	errUnknown  = errors.New("Unknown command")
	errBadValue = errors.New("Bad value")
)

// request runs a new request, if one is there, and answers it; it reports whether it did.
func (s *Sim) request() bool {
	b, err := os.ReadFile(s.files.Request)
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	seq := strings.TrimRight(lines[0], "\r")
	if seq == "" || seq == s.lastSeq || len(seq) > 23 {
		return false
	}
	s.lastSeq = seq
	answer := seq + " ok"
	s.mu.Lock()
	for i, line := range lines[1:] {
		if i == 16 {
			break
		}
		if err := s.run(strings.TrimSpace(line)); err != nil {
			answer = fmt.Sprintf("%s error %d: %v", seq, i+1, err)
			break
		}
	}
	s.mu.Unlock()
	q2.WriteFile(s.files.Done, []byte(answer+"\n"))
	return true
}

// eqRequest answers a new live EQ request, if one is there, as q2-pod's patch/addon_eq.c does: get,
// on and off, or a preset, which plays. ponytail: a preset is kept as it came, where the firmware
// checks it (peq_parse) and answers its own text of it; a sim that refuses one would need peq_parse.
func (s *Sim) eqRequest() {
	if s.EQ == "" {
		return
	}
	b, err := os.ReadFile(s.EQ)
	seq, body, _ := strings.Cut(string(b), "\n")
	if err != nil || seq == "" || seq == s.eqSeq {
		return
	}
	s.eqSeq = seq
	switch strings.TrimSpace(body) {
	case "get":
	case "on":
		s.eqMode = "peq"
	case "off":
		s.eqMode = "off"
	default:
		s.eqMode, s.eqPreset = "peq", body
	}
	q2.WriteFile(s.EQDone, []byte(seq+" ok\nmode "+s.eqMode+"\n"+s.eqPreset))
}

// run runs one command line.
func (s *Sim) run(line string) error {
	op, arg, _ := strings.Cut(line, " ")
	num := func(lo, hi int) (int, error) {
		n, err := strconv.Atoi(arg)
		if err != nil || n < lo || n > hi {
			return 0, errBadValue
		}
		return n, nil
	}
	index := func() (int, error) {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 0 || n >= len(s.queue) {
			return 0, errNoSong
		}
		return n, nil
	}
	_, playing := s.song()
	switch op {
	case "play", "pause", "toggle":
		if !playing {
			return errNothing
		}
		if op == "toggle" {
			op = "play"
			if s.status == "playing" {
				op = "pause"
			}
		}
		if op == "play" && s.status != "playing" {
			s.started, s.status = time.Now(), "playing"
		} else if op == "pause" && s.status == "playing" {
			s.posMs, s.status = s.elapsed(), "paused"
		}
	case "next", "prev":
		if !playing {
			return errNothing
		}
		at := s.at
		switch {
		case op == "next":
			at = (at + 1) % len(s.order)
		case s.elapsed() > 10000:
		case at > 0:
			at--
		}
		s.startAt(at, 0, s.status == "playing")
	case "seek":
		ms, err := num(0, 1<<30)
		if err != nil {
			return err
		}
		cur, ok := s.song()
		if !ok {
			return errNothing
		}
		s.posMs, s.started = min(ms, lengthOf(cur)), time.Now()
	case "volume":
		v, err := num(0, 100)
		if err != nil {
			return err
		}
		s.volume = v
	case "shuffle":
		v, err := num(0, 4)
		if err != nil {
			return err
		}
		s.shuffle = v
		s.reorder(max(s.pos(), 0))
	case "repeat":
		v, err := num(0, 5)
		if err != nil {
			return err
		}
		s.repeat = v
	case "heart":
		v, err := num(0, 1)
		if err != nil {
			return err
		}
		cur, ok := s.song()
		if !ok {
			return errNothing
		}
		s.hearts[cur.Path] = v == 1
	case "jump":
		i, err := index()
		if err != nil {
			return err
		}
		for at, q := range s.order {
			if q == i {
				s.startAt(at, 0, true)
			}
		}
	case "playnext":
		i, err := index()
		if err != nil {
			return err
		}
		if i == s.pos() {
			return errBadValue
		}
		s.playNext(i)
	case "remove":
		i, err := index()
		if err != nil {
			return err
		}
		if i == s.pos() {
			return errBadValue
		}
		s.remove(i)
	case "load":
		songs := s.list()
		n, err := strconv.Atoi(arg)
		if err != nil || n < 0 || n >= len(songs) {
			return errNoSong
		}
		s.setQueue(songs, n)
		s.startAt(s.at, 0, true)
	case "insert":
		if arg != "next" && arg != "end" {
			return errBadValue
		}
		songs := s.list()
		if len(s.queue) == 0 {
			s.setQueue(songs, 0)
			s.startAt(0, 0, true)
			return nil
		}
		s.insert(songs, arg == "next")
	case "key", "wheel", "touch", "wake":
		return s.input(op, arg)
	default:
		return errUnknown
	}
	return nil
}

// list is the songs of the app's .list file that are on the card.
func (s *Sim) list() []Song {
	b, _ := os.ReadFile(s.files.List)
	var out []Song
	for _, line := range strings.Split(string(b), "\n") {
		rel, ok := player.Rel(strings.TrimSpace(line))
		if !ok || strings.Contains("/"+rel+"/", "/../") || len(out) == 5000 {
			continue
		}
		if x, ok := s.lib.Song(rel); ok {
			out = append(out, x)
		}
	}
	return out
}

// playNext moves queue index i to play after the song playing.
func (s *Sim) playNext(i int) {
	at := -1
	for k, q := range s.order {
		if q == i {
			at = k
		}
	}
	o := append(s.order[:at:at], s.order[at+1:]...)
	if at < s.at {
		s.at--
	}
	s.order = append(o[:s.at+1], append([]int{i}, o[s.at+1:]...)...)
}

// remove takes queue index i out, renumbering the indices after it.
func (s *Sim) remove(i int) {
	s.queue = append(s.queue[:i:i], s.queue[i+1:]...)
	var o []int
	for k, q := range s.order {
		switch {
		case q == i:
			if k < s.at {
				s.at--
			}
			continue
		case q > i:
			q--
		}
		o = append(o, q)
	}
	s.order = o
}

// insert adds songs after the song playing, or at the end, in the queue and in the play order.
func (s *Sim) insert(songs []Song, next bool) {
	at := len(s.queue)
	if next {
		at = s.pos() + 1
	}
	s.queue = append(s.queue[:at:at], append(songs, s.queue[at:]...)...)
	added := make([]int, len(songs))
	for k := range songs {
		added[k] = at + k
	}
	for k, q := range s.order {
		if q >= at {
			s.order[k] = q + len(songs)
		}
	}
	where := len(s.order)
	if next {
		where = s.at + 1
	}
	s.order = append(s.order[:where:where], append(added, s.order[where:]...)...)
}
