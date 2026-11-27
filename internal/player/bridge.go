// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package player

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/DiamondBond/q2-deck/internal/q2"
)

// Bridge follows the firmware's state and queue and sends it the app's requests.
type Bridge struct {
	files Files
	Wait  time.Duration // how long an answer may take
	Poll  time.Duration // how often .player.done is looked at meanwhile

	onChange func() // the state or the queue changed, or the state file came or went

	mu       sync.Mutex
	snap     Snapshot
	stateKey fileKey
	queue    Queue
	queueKey fileKey
	capsKey  fileKey
	pending  []*request
	wake     chan struct{}
}

// Files are the paths of the interface in a /tmp folder, for the app id.
type Files struct {
	State, Queue, Caps string
	Request, Done      string
	List               string
}

// FilesIn is the interface's paths in tmp for app id.
func FilesIn(tmp, id string) Files {
	return Files{
		State:   filepath.Join(tmp, "q2-player"),
		Queue:   filepath.Join(tmp, "q2-player.queue"),
		Caps:    filepath.Join(tmp, "q2-addon.caps"),
		Request: filepath.Join(tmp, "q2-"+id+".player"),
		Done:    filepath.Join(tmp, "q2-"+id+".player.done"),
		List:    filepath.Join(tmp, "q2-"+id+".list"),
	}
}

// Snapshot is the state as last read.
type Snapshot struct {
	State
	Present bool      // the state file is there
	Anchor  time.Time // when Sec was seen to change: that second's start
}

// PosMs is the position at now: the second the firmware reports and, while playing, the time since
// that second began, up to the next.
func (s Snapshot) PosMs(now time.Time) int {
	if s.Sec < 0 {
		return 0
	}
	ms := s.Sec * 1000
	if s.Status == "playing" && !s.Anchor.IsZero() {
		ms += int(min(max(now.Sub(s.Anchor).Milliseconds(), 0), 999))
	}
	return ms
}

// New is a bridge over files; onChange is called from its goroutines.
func New(files Files, onChange func()) *Bridge {
	return &Bridge{files: files, Wait: 3 * time.Second, Poll: 15 * time.Millisecond, onChange: onChange,
		wake: make(chan struct{}, 1)}
}

// Capable is whether the firmware has the player interface: the word player in its caps file.
func (b *Bridge) Capable() bool { return b.Has("player") }

// Has is whether the firmware's caps file lists word, read each time, as an update can change it.
func (b *Bridge) Has(word string) bool {
	caps, _ := os.ReadFile(b.files.Caps)
	return slices.Contains(strings.Fields(string(caps)), word)
}

// Snapshot is the state as last read.
func (b *Bridge) Snapshot() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snap
}

// Queue is the queue as last read.
func (b *Bridge) Queue() Queue {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.queue
}

// Run follows the files and sends requests until stop closes. It removes a request left by an
// earlier run first, so it is never sent now.
func (b *Bridge) Run(stop <-chan struct{}) {
	os.Remove(b.files.Request)
	os.Remove(b.files.Done)
	go b.sender(stop)
	b.refresh()
	changed := make(chan struct{}, 1)
	every := 2 * time.Second // a safety net under inotify
	if n, err := newNotifier(filepath.Dir(b.files.State)); err == nil {
		go n.run(map[string]bool{filepath.Base(b.files.State): true, filepath.Base(b.files.Queue): true,
			filepath.Base(b.files.Caps): true}, changed)
		defer n.close()
	} else {
		every = 100 * time.Millisecond
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-changed:
		case <-t.C:
		}
		b.refresh()
	}
}

// fileKey tells a file's versions apart: each is renamed into place, a new inode.
type fileKey struct {
	ino, size, mtime int64
	there            bool
}

func keyOf(path string) fileKey {
	info, err := os.Stat(path)
	if err != nil {
		return fileKey{}
	}
	k := fileKey{size: info.Size(), mtime: info.ModTime().UnixNano(), there: true}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		k.ino = int64(st.Ino)
	}
	return k
}

// refresh reads the files that changed since the last look; it reports whether anything did.
func (b *Bridge) refresh() bool {
	sk, qk, ck := keyOf(b.files.State), keyOf(b.files.Queue), keyOf(b.files.Caps)
	b.mu.Lock()
	same := sk == b.stateKey && qk == b.queueKey && ck == b.capsKey
	b.mu.Unlock()
	if same {
		return false
	}
	var text, qtext []byte
	if sk.there {
		text, _ = os.ReadFile(b.files.State)
	}
	if qk.there {
		qtext, _ = os.ReadFile(b.files.Queue)
	}
	now := time.Now()
	b.mu.Lock()
	changed := ck != b.capsKey
	b.capsKey = ck
	if sk != b.stateKey {
		b.stateKey = sk
		old := b.snap
		next := Snapshot{Present: sk.there && text != nil, Anchor: old.Anchor}
		if next.Present {
			next.State = ParseState(string(text))
		}
		if next.Sec != old.Sec || next.Status != old.Status || next.Path != old.Path {
			next.Anchor = now
		}
		b.snap = next
		changed = true
	}
	if qk != b.queueKey {
		b.queueKey = qk
		if qk.there && qtext != nil {
			b.queue = ParseQueue(string(qtext))
		} else {
			b.queue = Queue{}
		}
		changed = true
	}
	b.mu.Unlock()
	if changed {
		b.onChange()
	}
	return changed
}

// Command is one request line, and the songs a load or insert takes (paths from the card's root).
type Command struct {
	Line string
	List []string
	// Latest names a command only the latest of which matters, such as volume or seek: one waiting
	// last in line to be sent is replaced, and both callers get the answer to the one sent.
	Latest string
	// Ticks are a wheel command's: one waiting last in line takes these too, its line their sum,
	// as long as that stays within the firmware's ±50.
	Ticks int
	// Input is a key, wheel, touch or wake: the state isn't waited for after its answer, so a
	// gesture's commands follow one another as fast as the firmware takes them.
	Input bool
}

// MaxTicks is the most wheel ticks one command takes.
const MaxTicks = 50

// Wheel is the command for n ticks of the click wheel.
func Wheel(n int) Command {
	return Command{Line: fmt.Sprintf("wheel %d", n), Latest: "wheel", Ticks: n, Input: true}
}

// Answer is the firmware's.
type Answer struct {
	OK    bool
	Error string // the firmware's reason, or ErrNoAnswer's
}

var ErrNoAnswer = errors.New("The Q2 didn't answer")

type request struct {
	cmd     Command
	waiters []chan Answer
}

// Do sends c and waits for the firmware's answer.
func (b *Bridge) Do(c Command) Answer {
	reply := make(chan Answer, 1)
	b.mu.Lock()
	queued := false
	if n := len(b.pending); c.Latest != "" && n > 0 && b.pending[n-1].cmd.Latest == c.Latest {
		r := b.pending[n-1]
		if c.Ticks != 0 {
			if sum := r.cmd.Ticks + c.Ticks; sum != 0 && sum >= -MaxTicks && sum <= MaxTicks {
				r.cmd, r.waiters, queued = Wheel(sum), append(r.waiters, reply), true
			}
		} else {
			r.cmd, r.waiters, queued = c, append(r.waiters, reply), true
		}
	}
	if !queued {
		b.pending = append(b.pending, &request{cmd: c, waiters: []chan Answer{reply}})
	}
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
	return <-reply
}

// sender sends the pending requests in turn.
func (b *Bridge) sender(stop <-chan struct{}) {
	for {
		b.mu.Lock()
		var r *request
		if len(b.pending) > 0 {
			r, b.pending = b.pending[0], b.pending[1:]
		}
		b.mu.Unlock()
		if r == nil {
			select {
			case <-stop:
				b.failPending()
				return
			case <-b.wake:
			}
			continue
		}
		a := b.send(r.cmd, stop)
		for _, w := range r.waiters {
			w <- a
		}
	}
}

// failPending answers the requests never sent, as the app stops.
func (b *Bridge) failPending() {
	b.mu.Lock()
	p := b.pending
	b.pending = nil
	b.mu.Unlock()
	for _, r := range p {
		for _, w := range r.waiters {
			w <- Answer{Error: ErrNoAnswer.Error()}
		}
	}
}

// send writes the list, if any, and the request, then waits for the answer, and for the state the
// firmware writes after it.
func (b *Bridge) send(c Command, stop <-chan struct{}) Answer {
	if c.List != nil {
		var list strings.Builder
		for _, rel := range c.List {
			list.WriteString(Abs(rel) + "\n")
		}
		if err := q2.WriteFile(b.files.List, []byte(list.String())); err != nil {
			return Answer{Error: "Couldn't ask the Q2: " + err.Error()}
		}
	}
	seq := q2.Key(12) // random, so never one an earlier run sent
	if err := q2.WriteFile(b.files.Request, []byte(seq+"\n"+c.Line+"\n")); err != nil {
		return Answer{Error: "Couldn't ask the Q2: " + err.Error()}
	}
	t := time.NewTicker(b.Poll)
	defer t.Stop()
	end := time.Now().Add(b.Wait)
	for time.Now().Before(end) {
		select {
		case <-stop:
			return Answer{Error: ErrNoAnswer.Error()}
		case <-t.C:
		}
		done, err := os.ReadFile(b.files.Done)
		if err != nil {
			continue
		}
		if a, ok := ParseAnswer(string(done), seq); ok {
			if a.OK && !c.Input {
				b.settle(stop)
			}
			return a
		}
	}
	return Answer{Error: ErrNoAnswer.Error()}
}

// settle reads the state the firmware writes right after an answer, waiting for it a little, so a
// command's reply carries the version that shows it.
func (b *Bridge) settle(stop <-chan struct{}) {
	for i := 0; i < 10 && !b.refresh(); i++ {
		select {
		case <-stop:
			return
		case <-time.After(b.Poll):
		}
	}
}

// ParseAnswer reads a .player.done file; false when it answers another seq.
func ParseAnswer(done, seq string) (Answer, bool) {
	line, _, _ := strings.Cut(done, "\n")
	status, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), seq+" ")
	if !ok {
		return Answer{}, false
	}
	if status == "ok" {
		return Answer{OK: true}, true
	}
	why := strings.TrimPrefix(status, "error ")
	if n, rest, ok := strings.Cut(why, ": "); ok && strings.Trim(n, "0123456789") == "" {
		why = rest // "1: No output connected": the line number means nothing to the page
	}
	return Answer{Error: why}, true
}
