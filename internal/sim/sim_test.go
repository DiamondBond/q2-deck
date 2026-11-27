// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package sim

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
)

type fakeLib map[string]Song

func (l fakeLib) Song(rel string) (Song, bool) { s, ok := l[rel]; return s, ok }
func (l fakeLib) Albums() [][]Song {
	return [][]Song{{l["d"]}, {l["a"], l["b"], l["c"]}, {l["e"]}}
}

func testSim(t *testing.T) (*Sim, player.Files) {
	lib := fakeLib{}
	for _, p := range []string{"a", "b", "c", "d", "e"} {
		lib[p] = Song{Path: p, Title: strings.ToUpper(p), Ms: 60000}
	}
	f := player.FilesIn(t.TempDir(), "deck")
	s := New(f, lib)
	s.tick()
	return s, f
}

func paths(s *Sim) string {
	var b strings.Builder
	for _, q := range s.order {
		b.WriteString(s.queue[q].Path)
	}
	return b.String()
}

func TestCommands(t *testing.T) {
	s, f := testSim(t)
	st := player.ParseState(s.written)
	if strings.Contains(s.written, "accent=") {
		t.Fatal("an accent without -accent")
	}
	if st.Status != "paused" || st.Path != "/mnt/mmc/a" || st.Count != 3 || st.Len != 60 {
		t.Fatalf("%+v", st)
	}
	must := func(line string, want error) {
		t.Helper()
		if err := s.run(line); err != want {
			t.Fatalf("%s: %v", line, err)
		}
	}
	must("play", nil)
	must("seek 30500", nil)
	if e := s.elapsed(); e < 30500 || e > 30600 {
		t.Fatal(e)
	}
	must("pause", nil)
	must("volume 101", errBadValue)
	must("volume 70", nil)
	must("jump 2", nil)
	must("jump 3", errNoSong)
	must("playnext 0", nil) // c playing, then a
	if paths(s) != "bca" || s.pos() != 2 {
		t.Fatalf("%s at %d", paths(s), s.pos())
	}
	os.WriteFile(f.List, []byte("/mnt/mmc/d\n/mnt/mmc/missing\n/mnt/mmc/../x\n/mnt/mmc/e\n"), 0o644)
	must("insert next", nil)
	if paths(s) != "bcdea" {
		t.Fatal(paths(s))
	}
	must("remove 2", errBadValue) // c, playing
	must("remove 0", nil)
	if paths(s) != "bcde" || s.pos() != 1 {
		t.Fatal(paths(s))
	}
	must("load 1", nil)
	if paths(s) != "de" || s.pos() != 1 || s.status != "playing" {
		t.Fatalf("%s %d %s", paths(s), s.pos(), s.status)
	}
	must("shuffle 9", errBadValue)
	must("dance", errUnknown)
	must("heart 1", nil)
	s.Accent = "447cdd"
	s.write()
	if st := player.ParseState(s.written); !st.Heart || st.Volume != 70 || st.Path != "/mnt/mmc/e" || st.Accent != "447cdd" {
		t.Fatalf("%+v", st)
	}
}

func TestQueueOrder(t *testing.T) {
	s, _ := testSim(t)
	s.run("jump 1")   // b plays
	s.run("remove 0") // a goes: b is index 0 now
	if paths(s) != "bc" || s.pos() != 0 {
		t.Fatalf("%s %d", paths(s), s.pos())
	}
	s.run("shuffle 1")
	s.write()
	st := player.ParseState(s.written)
	if !reflect.DeepEqual(st.UpNext, []int{1}) || st.Pos != 0 {
		t.Fatalf("%+v", st)
	}
}

// At a song's end the next plays, and the last stops unless Repeat goes round.
func TestEnd(t *testing.T) {
	s, _ := testSim(t)
	s.repeat = 2
	s.run("jump 2")
	s.started = time.Now().Add(-61 * time.Second)
	s.tick()
	if s.status != "stopped" {
		t.Fatal(s.status)
	}
	s.repeat = 5
	s.run("jump 2")
	s.started = time.Now().Add(-61 * time.Second)
	s.tick()
	if s.status != "playing" || s.pos() != 0 {
		t.Fatal(s.status, s.pos())
	}
	s.run("jump 1")
	s.run("next")
	if s.pos() != 2 {
		t.Fatal(s.pos())
	}
	s.run("prev")
	if s.pos() != 1 {
		t.Fatal(s.pos())
	}
}

// The files: a request answered in .player.done, ok or with the line refused.
func TestRequests(t *testing.T) {
	s, f := testSim(t)
	os.WriteFile(f.Request, []byte("S1\nplay\njump 7\nnext\n"), 0o644)
	if !s.request() || s.request() {
		t.Fatal("not taken once")
	}
	if b, _ := os.ReadFile(f.Done); string(b) != "S1 error 2: No such song in the queue\n" {
		t.Fatalf("%q", b)
	}
	if s.status != "playing" || s.pos() != 0 {
		t.Fatal("the line before the error didn't run")
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { s.Run(stop); close(done) }()
	time.Sleep(150 * time.Millisecond)
	close(stop)
	<-done
	if _, err := os.Stat(f.State); err == nil {
		t.Fatal("state left behind")
	}
	if b, _ := os.ReadFile(f.Caps); !strings.Contains(string(b), "player") {
		t.Fatal("caps")
	}
}

// The screen follows the input: the wheel moves Home's selection, Centre opens a list of albums and
// plays one, Return goes back, a tap presses a row, and the screen goes dark and the first input
// only lights it.
func TestScreen(t *testing.T) {
	s, _ := testSim(t)
	src := s.Screen()
	frame := make([]uint16, 375*320)
	grab := func() []uint16 {
		t.Helper()
		if err := src.Grab(frame); err != nil {
			t.Fatal(err)
		}
		return append([]uint16(nil), frame...)
	}
	must := func(line string) {
		t.Helper()
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.run(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	home := grab()
	must("wheel 1")
	if s.ui.homeSel != 1 || reflect.DeepEqual(grab(), home) {
		t.Fatal("the wheel moved nothing")
	}
	must("key centre down")
	if s.ui.page != pageHome {
		t.Fatal("acted on the press")
	}
	must("key centre up")
	if s.ui.page != pageList {
		t.Fatal("no list")
	}
	must("wheel 2")
	must("key centre") // the third album, e
	if s.ui.page != pageNow || s.status != "playing" || s.queue[0].Path != "e" {
		t.Fatalf("%d %s %+v", s.ui.page, s.status, s.queue)
	}
	grab()
	must("key return")
	must("key return")
	if s.ui.page != pageHome || s.ui.homeSel != 1 {
		t.Fatal("not back home")
	}
	must("touch d 30 40") // Now Playing's row, tapped
	must("touch m 32 41")
	must("touch u 32 41")
	if s.ui.page != pageNow || reflect.DeepEqual(grab(), home) {
		t.Fatal("tap")
	}
	must("wheel -3") // the volume, on Now Playing
	if s.volume != 37 {
		t.Fatal(s.volume)
	}
	for _, bad := range []string{"wheel 0", "wheel 51", "key menu", "key centre sideways", "touch x 1 1", "touch d 375 0"} {
		s.mu.Lock()
		err := s.run(bad)
		s.mu.Unlock()
		if err != errBadValue {
			t.Errorf("%s: %v", bad, err)
		}
	}

	s.mu.Lock()
	s.ui.used = time.Now().Add(-screenTimeout - time.Second)
	s.mu.Unlock()
	before := grab()
	s.mu.Lock()
	s.volume = 3 // dark, the screen keeps its last frame
	s.mu.Unlock()
	if !reflect.DeepEqual(grab(), before) {
		t.Fatal("drawn while dark")
	}
	s.mu.Lock()
	s.write()
	dark := player.ParseState(s.written).Screen
	s.mu.Unlock()
	if dark != "off" {
		t.Fatal(dark)
	}
	must("key return") // only lights it
	if s.ui.page != pageNow {
		t.Fatal("the waking key acted")
	}
	grab()
}
