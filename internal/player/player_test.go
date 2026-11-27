// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package player

import (
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/q2"
)

func TestParseState(t *testing.T) {
	s := ParseState("status=playing\r\npath=/mnt/mmc/A/b.flac\ntitle=a=b\nsec=61\nlen=\nvolume=42\nheart=1\n" +
		"upnext=3, 4,x,5\nnew=thing\nshuffle=2\n")
	if s.Status != "playing" || s.Path != "/mnt/mmc/A/b.flac" || s.Title != "a=b" || s.Sec != 61 || s.Len != -1 ||
		s.Volume != 42 || !s.Heart || s.Shuffle != 2 || !reflect.DeepEqual(s.UpNext, []int{3, 4, 5}) {
		t.Fatalf("%+v", s)
	}
	if s := ParseState(""); s.Sec != -1 || s.Len != -1 {
		t.Fatalf("%+v", s)
	}
}

func TestAccent(t *testing.T) {
	for v, want := range map[string]string{"447cdd": "447cdd", "#447CDD": "447cdd", "447cdd Cobalt": "447cdd",
		" 8a8a8a\r": "8a8a8a", "": "", "447cd": "", "447cddd": "", "zz7cdd": "", "#": ""} {
		if got := ParseState("accent=" + v + "\n").Accent; got != want {
			t.Errorf("%q: %q", v, got)
		}
	}
	if ParseState("status=paused\n").Accent != "" {
		t.Error("an accent from older firmware's state")
	}
}

func TestParseQueue(t *testing.T) {
	q := ParseQueue("c0ffee\n/mnt/mmc/a.flac\tA\tArt\tAl\tAA\t3\t0\t0\n/mnt/mmc/b.flac\tB\n\nmore\t7000\n")
	if q.Hash != "c0ffee" || len(q.Items) != 2 || q.Total != 7000 || q.Items[0].Track != 3 || q.Items[1].Title != "B" {
		t.Fatalf("%+v", q)
	}
	if q := ParseQueue(""); q.Hash != "" || len(q.Items) != 0 {
		t.Fatalf("%+v", q)
	}
}

func TestPaths(t *testing.T) {
	if r, ok := Rel("/mnt/mmc/Music/a.flac"); !ok || r != "Music/a.flac" || Abs(r) != "/mnt/mmc/Music/a.flac" {
		t.Fatal(r)
	}
	for _, p := range []string{"", "/mnt/mmc", "/mnt/mmc/", "/mnt/mmcx/a", "/tmp/a"} {
		if _, ok := Rel(p); ok {
			t.Errorf("%q", p)
		}
	}
}

func TestPosMs(t *testing.T) {
	now := time.Now()
	s := Snapshot{State: State{Status: "playing", Sec: 10}, Anchor: now.Add(-400 * time.Millisecond)}
	if p := s.PosMs(now); p < 10400 || p > 10450 {
		t.Fatal(p)
	}
	s.Anchor = now.Add(-5 * time.Second)
	if p := s.PosMs(now); p != 10999 {
		t.Fatal(p) // never into the next second, which the firmware hasn't reported
	}
	s.Status = "paused"
	if p := s.PosMs(now); p != 10000 {
		t.Fatal(p)
	}
}

func TestParseAnswer(t *testing.T) {
	for done, want := range map[string]Answer{
		"S1 ok\n":                         {OK: true},
		"S1 error 2: No output connected": {Error: "No output connected"},
		"S1 error Bad value":              {Error: "Bad value"},
	} {
		if a, ok := ParseAnswer(done, "S1"); !ok || a != want {
			t.Errorf("%q: %+v", done, a)
		}
	}
	if _, ok := ParseAnswer("S12 ok", "S1"); ok {
		t.Error("another seq taken")
	}
}

// firmware plays Q2 Pod's side until the test ends: the caps say player, and each new request is
// answered with answer(seq, lines), after which the state file is written again.
func firmware(t *testing.T, f Files, delay time.Duration, answer func(seq string, lines []string) string) *[]string {
	os.WriteFile(f.Caps, []byte("pages art player sort\n"), 0o644)
	var mu sync.Mutex
	var seen []string
	stop, gone := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(stop); <-gone })
	go func() {
		defer close(gone)
		last, n := "", 0
		for {
			select {
			case <-stop:
				return
			case <-time.After(delay):
			}
			req, err := os.ReadFile(f.Request)
			lines := strings.Split(strings.TrimSpace(string(req)), "\n")
			if err != nil || lines[0] == last {
				continue
			}
			last = lines[0]
			mu.Lock()
			seen = append(seen, lines[1:]...)
			mu.Unlock()
			q2.WriteFile(f.Done, []byte(answer(lines[0], lines[1:])+"\n"))
			n++
			q2.WriteFile(f.State, []byte("status=playing\nsec="+strings.Repeat("1", n)+"\n"))
		}
	}()
	return &seen
}

func testBridge(t *testing.T) (*Bridge, Files, chan struct{}) {
	f := FilesIn(t.TempDir(), "deck")
	changes := make(chan struct{}, 100)
	b := New(f, func() { changes <- struct{}{} })
	b.Wait = 500 * time.Millisecond
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { b.Run(stop); close(done) }()
	t.Cleanup(func() { close(stop); <-done })
	return b, f, changes
}

func TestBridge(t *testing.T) {
	b, f, changes := testBridge(t)
	if b.Capable() {
		t.Fatal("capable without caps")
	}
	os.WriteFile(f.Done, []byte("OLD ok\n"), 0o644) // a stale answer is passed over
	firmware(t, f, 10*time.Millisecond, func(seq string, lines []string) string {
		if lines[0] == "jump 99" {
			return seq + " error 1: No such song in the queue"
		}
		return seq + " ok"
	})
	if !b.Capable() {
		t.Fatal("not capable")
	}
	if a := b.Do(Command{Line: "play"}); !a.OK {
		t.Fatalf("%+v", a)
	}
	if s := b.Snapshot(); !s.Present || s.Sec != 1 { // the state after the answer is read before Do returns
		t.Fatalf("%+v", s)
	}
	if a := b.Do(Command{Line: "jump 99"}); a.OK || a.Error != "No such song in the queue" {
		t.Fatalf("%+v", a)
	}
	if a := b.Do(Command{Line: "load 1", List: []string{"A/1.flac", "B/2.flac"}}); !a.OK {
		t.Fatalf("%+v", a)
	}
	if l, _ := os.ReadFile(f.List); string(l) != "/mnt/mmc/A/1.flac\n/mnt/mmc/B/2.flac\n" {
		t.Fatalf("%q", l)
	}
	select {
	case <-changes:
	case <-time.After(time.Second):
		t.Fatal("no change told")
	}
	// The state and queue followed as the firmware writes them.
	q2.WriteFile(f.Queue, []byte("h1\n/mnt/mmc/a.flac\tA\n"))
	deadline := time.Now().Add(3 * time.Second)
	for b.Queue().Hash != "h1" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if q := b.Queue(); q.Hash != "h1" || len(q.Items) != 1 {
		t.Fatalf("%+v", q)
	}
	os.Remove(f.State)
	for b.Snapshot().Present && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if b.Snapshot().Present {
		t.Fatal("still present")
	}
}

func TestBridgeTimeout(t *testing.T) {
	b, f, _ := testBridge(t)
	b.Wait = 200 * time.Millisecond
	firmware(t, f, 10*time.Millisecond, func(seq string, lines []string) string { return "OTHER ok" })
	began := time.Now()
	if a := b.Do(Command{Line: "play"}); a.OK || a.Error != ErrNoAnswer.Error() || time.Since(began) < 200*time.Millisecond {
		t.Fatalf("%+v after %v", a, time.Since(began))
	}
}

// Volumes sent while one is with the firmware become one request, the latest, and every caller gets
// its answer; a command between them keeps its place.
func TestCoalesce(t *testing.T) {
	b, f, _ := testBridge(t)
	b.Wait = 2 * time.Second
	seen := firmware(t, f, 100*time.Millisecond, func(seq string, lines []string) string { return seq + " ok" })
	var wg sync.WaitGroup
	results := make([]Answer, 6)
	do := func(i int, c Command) {
		defer wg.Done()
		results[i] = b.Do(c)
	}
	wg.Add(1)
	go do(0, Command{Line: "volume 10", Latest: "volume"})
	time.Sleep(30 * time.Millisecond) // the first is with the firmware now
	for i, v := range []string{"20", "30", "40"} {
		wg.Add(1)
		go do(i+1, Command{Line: "volume " + v, Latest: "volume"})
		time.Sleep(5 * time.Millisecond)
	}
	wg.Add(1)
	go do(4, Command{Line: "next"})
	time.Sleep(5 * time.Millisecond)
	wg.Add(1)
	go do(5, Command{Line: "volume 50", Latest: "volume"})
	wg.Wait()
	for i, a := range results {
		if !a.OK {
			t.Errorf("%d: %+v", i, a)
		}
	}
	if !reflect.DeepEqual(*seen, []string{"volume 10", "volume 40", "next", "volume 50"}) {
		t.Fatalf("sent %q", *seen)
	}
}

// Wheel ticks waiting to be sent add up (within ±50), a gesture's moves keep only the latest
// between its down and its lift, and the order of everything else holds.
func TestCoalesceInput(t *testing.T) {
	b, f, _ := testBridge(t)
	b.Wait = 2 * time.Second
	seen := firmware(t, f, 100*time.Millisecond, func(seq string, lines []string) string { return seq + " ok" })
	var wg sync.WaitGroup
	send := func(c Command) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if a := b.Do(c); !a.OK {
				t.Errorf("%s: %+v", c.Line, a)
			}
		}()
		time.Sleep(5 * time.Millisecond)
	}
	move := func(x int) Command {
		return Command{Line: "touch m " + strconv.Itoa(x) + " 5", Latest: "touch m", Input: true}
	}
	send(Command{Line: "key centre", Input: true})
	time.Sleep(30 * time.Millisecond) // with the firmware now
	send(Wheel(3))
	send(Wheel(-1))
	send(Wheel(40))
	send(Wheel(20)) // 42 + 20 is past 50: a request of its own
	send(Command{Line: "touch d 1 5", Input: true})
	send(move(2))
	send(move(3))
	send(move(4))
	send(Command{Line: "touch u 4 5", Input: true})
	wg.Wait()
	want := []string{"key centre", "wheel 42", "wheel 20", "touch d 1 5", "touch m 4 5", "touch u 4 5"}
	if !reflect.DeepEqual(*seen, want) {
		t.Fatalf("sent %q", *seen)
	}
}
