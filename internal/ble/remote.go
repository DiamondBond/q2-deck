// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package ble serves Deck's playback remote over the Q2's BlueZ daemon.
package ble

import (
	"context"
	"crypto/subtle"
	"fmt"
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/q2"
)

// Remote is off until turned on at the Q2. Only the Q2 gets the code, never the advertisement
// or the web API. Turning it off cancels even a registration waiting for BlueZ.
type Remote struct {
	name    string
	state   func(string) []byte
	command func(string) string
	wake    chan struct{}

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	detail string
}

func New(name string, state func(string) []byte, command func(string) string) *Remote {
	return &Remote{name: name, state: state, command: command, wake: make(chan struct{}, 1)}
}

func (r *Remote) Status() (on bool, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ctx != nil, r.detail
}

func (r *Remote) Toggle() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx != nil {
		r.cancel()
		r.ctx, r.cancel, r.detail = nil, nil, ""
		return false
	}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.detail = "Starting Bluetooth remote…"
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return true
}

func (r *Remote) show(ctx context.Context, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() == nil {
		r.detail = detail
	}
}

// Run retries while the radio is off or bluetoothd is starting, with a new code on each link.
func (r *Remote) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-r.wake:
		}
		r.mu.Lock()
		ctx := r.ctx
		r.mu.Unlock()
		for ctx != nil && ctx.Err() == nil {
			why := r.serve(ctx, stop)
			r.show(ctx, why)
			select {
			case <-stop:
				return
			case <-ctx.Done():
			case <-time.After(4 * time.Second):
			}
		}
	}
}

// One phone at a time. A new connection, even from the same address, needs a fresh code.
// The cached bytes keep an ATT long read on one snapshot while the song changes.
type session struct {
	remote *Remote
	ctx    context.Context

	mu      sync.Mutex
	code    string
	peer    string
	last    time.Time
	tried   int
	locked  time.Time
	value   []byte
	message string
}

func (s *session) ready() {
	s.code, s.peer, s.value, s.message = q2.PIN(6), "", nil, ""
	s.remote.show(s.ctx, fmt.Sprintf("%s · Code %s %s", s.remote.name, s.code[:3], s.code[3:]))
}

func (s *session) disconnected(device string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if device == s.peer && s.peer != "" {
		s.ready()
	}
}

func (s *session) expire() {
	if s.peer != "" && time.Since(s.last) > 2*time.Minute {
		s.ready()
	}
}

func (s *session) write(device, line string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || device == "" {
		return false
	}
	s.expire()
	if s.peer == "" {
		if s.code == "" || time.Now().Before(s.locked) {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(line), []byte("code "+s.code)) != 1 {
			s.tried++
			if s.tried >= 10 {
				s.tried, s.locked = 0, time.Now().Add(time.Minute)
			}
			return false
		}
		s.tried, s.peer, s.code, s.last = 0, device, "", time.Now()
		s.remote.show(s.ctx, "Phone connected")
		return true
	}
	if device != s.peer {
		return false
	}
	if line == "bye" {
		s.ready()
		return true
	}
	s.last = time.Now()
	s.message = s.remote.command(line)
	return true
}

func (s *session) read(device string, offset int) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if s.ctx.Err() != nil || s.peer == "" || device != s.peer {
		return nil, false
	}
	if offset == 0 {
		s.value = s.remote.state(s.message)
		s.message = ""
	}
	if offset < 0 || offset > len(s.value) {
		return nil, false
	}
	s.last = time.Now()
	return s.value[offset:], true
}
