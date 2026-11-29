// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package studio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DiamondBond/q2-eq-studio/internal/q2"
)

// The firmware's live EQ, on a Q2 Pod whose /tmp/q2-addon.caps has the word eq. A request is
// /tmp/q2-<id>.eq, written whole: a seq on its first line, then get, on, off or a preset in the
// card EQ folder's text format. The answer is /tmp/q2-<id>.eq.done, written whole: its first line
// "<seq> ok" or "<seq> error <reason>"; after ok, "mode off|3eq|peq" and the PEQ as preset text.
// The firmware reads a request once per new seq, on its 500 ms poll, and one replaced before it was
// read is never answered, so one goes at a time.

// Bridge is the live EQ's files for one app.
type Bridge struct {
	Caps, Req, Done string
	Wait            time.Duration // how long an answer may take

	mu sync.Mutex // one request at a time
}

// NewBridge is the live EQ of the app id, its files in tmp.
func NewBridge(tmp, id string) *Bridge {
	req := filepath.Join(tmp, "q2-"+id+".eq")
	return &Bridge{Caps: filepath.Join(tmp, "q2-addon.caps"), Req: req, Done: req + ".done", Wait: 3 * time.Second}
}

// Answer is the firmware's answer: OK with what plays (Mode) and the PEQ (Preset), or its Reason.
type Answer struct {
	OK           bool
	Reason       string
	Mode, Preset string
}

var ErrNoAnswer = errors.New("The Q2 didn't answer")

// Has is whether the firmware's caps list word, read each time: an update can change them.
func (b *Bridge) Has(word string) bool {
	caps, _ := os.ReadFile(b.Caps)
	return slices.Contains(strings.Fields(string(caps)), word)
}

// Live is whether the firmware takes an EQ.
func (b *Bridge) Live() bool { return b.Has("eq") }

// Ask sends body (get, on, off or a preset) and waits for its answer, or ErrNoAnswer.
func (b *Bridge) Ask(body string) (Answer, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	seq := q2.Key(12) // random, so never one an earlier run sent
	if err := q2.WriteFile(b.Req, []byte(seq+"\n"+body)); err != nil {
		return Answer{}, fmt.Errorf("Couldn't ask the Q2: %v", err)
	}
	for end := time.Now().Add(b.Wait); time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
		if done, err := os.ReadFile(b.Done); err == nil {
			if a, ok := parseAnswer(string(done), seq); ok {
				return a, nil
			}
		}
	}
	return Answer{}, ErrNoAnswer
}

// parseAnswer reads a .done file; ok is false when it answers another seq.
func parseAnswer(done, seq string) (Answer, bool) {
	lines := strings.SplitN(done, "\n", 3)
	status, ok := strings.CutPrefix(strings.TrimRight(lines[0], "\r"), seq+" ")
	if !ok {
		return Answer{}, false
	}
	if status != "ok" {
		return Answer{Reason: strings.TrimPrefix(status, "error ")}, true
	}
	a := Answer{OK: true}
	if len(lines) > 1 {
		a.Mode = strings.TrimPrefix(strings.TrimSpace(lines[1]), "mode ")
	}
	if len(lines) > 2 {
		a.Preset = lines[2]
	}
	return a, true
}
