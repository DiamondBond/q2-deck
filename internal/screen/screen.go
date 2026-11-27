// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package screen mirrors the Q2's screen to the page: the framebuffer read upright as RGB565, and a
// stream of frames to each page, each only the rectangles that changed since what that page last
// got, compressed (docs/api.md, The Q2's screen). The screen is read only while a page watches.
package screen

import (
	"sync"
	"time"
)

// The upright screen's size.
const (
	W = 375
	H = 320
)

// Source is where frames come from: the framebuffer, or the simulator's.
type Source interface {
	// Grab fills dst (W×H, row by row) with the screen as shown, upright, in RGB565.
	Grab(dst []uint16) error
	Close() error
}

// Mirror shares one source among the pages watching: it is opened for the first and closed after
// the last, and a frame grabbed for one page serves another that asks soon after.
type Mirror struct {
	open func() (Source, error)
	// off is the firmware's word that the screen is off (the state's screen=off): the framebuffer
	// keeps its last frame then, or is cleared, so only the firmware can say.
	off func() bool

	mu     sync.Mutex
	src    Source
	users  int
	frame  []uint16
	at     time.Time
	grabs  int // frames grabbed, for tests
	failed error
}

// NewMirror is a mirror of what open opens; off, when it says so, spares the grab.
func NewMirror(open func() (Source, error), off func() bool) *Mirror {
	return &Mirror{open: open, off: off}
}

// Join counts a page in, opening the source for the first.
func (m *Mirror) Join() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.users == 0 {
		src, err := m.open()
		if err != nil {
			return err
		}
		m.src, m.frame, m.at = src, make([]uint16, W*H), time.Time{}
	}
	m.users++
	return nil
}

// Leave counts a page out, closing the source after the last.
func (m *Mirror) Leave() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.users--; m.users == 0 {
		m.src.Close()
		m.src, m.frame = nil, nil
	}
}

// Frame copies into dst the screen as it is now, or as grabbed less than fresh ago, and reports
// whether it is on.
func (m *Mirror) Frame(dst []uint16, fresh time.Duration) (on bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.src == nil {
		return false, errClosed
	}
	if m.off != nil && m.off() {
		return false, nil
	}
	if now := time.Now(); m.at.IsZero() || now.Sub(m.at) >= fresh {
		m.failed = m.src.Grab(m.frame)
		m.at = now
		m.grabs++
	}
	copy(dst, m.frame)
	return m.failed == nil, m.failed
}

type mirrorError string

func (e mirrorError) Error() string { return string(e) }

const errClosed = mirrorError("screen: not joined")
