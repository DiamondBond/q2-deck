// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/DiamondBond/q2-deck/internal/screen"
)

const (
	maxWatchers   = 4                // pages watching the screen at once
	screenAlive   = 10 * time.Second // a keep-alive frame after this long without one
	defaultFPS    = 20
	maxFPS        = 30
	writeDeadline = 10 * time.Second
)

var watching atomic.Int32

// openScreen opens what the mirror reads: the simulator's screen, or the framebuffer.
func (a *app) openScreen() (screen.Source, error) {
	if a.sim != nil {
		return a.sim.Screen(), nil
	}
	return screen.OpenFB(a.opts.fb)
}

// screenReady is whether the page can show and drive the screen: the framebuffer can be read and
// the firmware takes input.
func (a *app) screenReady() bool {
	if !a.bridge.Has("input") {
		return false
	}
	if a.sim != nil {
		return true
	}
	f, err := os.Open(a.opts.fb)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// screen streams the Q2's screen (docs/api.md, The Q2's screen) at ?fps= frames a second at most:
// each tick takes the screen as it is and sends what changed since what this page got. A write that
// waits (a slow network) holds the next frame back, never queues it, and the next covers both.
func (w *web) screen(rw http.ResponseWriter, r *http.Request) {
	fps := defaultFPS
	if s := r.URL.Query().Get("fps"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxFPS {
			refuse(rw, http.StatusBadRequest, "fps is 1 to 30")
			return
		}
		fps = n
	}
	if !w.a.screenReady() {
		refuse(rw, http.StatusServiceUnavailable, "This Q2 Pod can't show its screen here: update it")
		return
	}
	if watching.Add(1) > maxWatchers {
		watching.Add(-1)
		refuse(rw, http.StatusServiceUnavailable, "Too many pages are showing the screen")
		return
	}
	defer watching.Add(-1)
	if err := w.a.mirror.Join(); err != nil {
		refuse(rw, http.StatusServiceUnavailable, "The Q2's screen can't be read: "+err.Error())
		return
	}
	defer w.a.mirror.Leave()
	w.a.stream(1)
	defer w.a.stream(-1)

	rc := http.NewResponseController(rw)
	h := rw.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	rw.WriteHeader(http.StatusOK)
	every := time.Second / time.Duration(fps)
	tick := time.NewTicker(every)
	defer tick.Stop()
	enc := screen.NewEncoder()
	frame := make([]uint16, screen.W*screen.H)
	sent := time.Now()
	for {
		now := time.Now()
		on, err := w.a.mirror.Frame(frame, every/2)
		if err != nil {
			return
		}
		rc.SetWriteDeadline(now.Add(writeDeadline))
		wrote, err := enc.Encode(rw, frame, on, now)
		if err == nil && !wrote && now.Sub(sent) >= screenAlive {
			err, wrote = screen.KeepAlive(rw), true
		}
		if err != nil {
			return
		}
		if wrote {
			if rc.Flush() != nil {
				return
			}
			sent = now
		}
		select {
		case <-r.Context().Done():
			return
		case <-w.a.quit:
			return
		case <-tick.C:
		}
	}
}
