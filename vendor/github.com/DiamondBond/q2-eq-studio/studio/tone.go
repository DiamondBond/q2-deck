// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package studio

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/DiamondBond/q2-eq-studio/internal/q2"
)

// The tone generator on the Q2's screen. The page writes ToneFile whole, every 2 s while its bar is
// open on the Q2; the screen run (internal/tonescreen) reads it and plays it. The run's pid is in ToneFile +
// ".up" while it is up, and quit=1 in ToneFile ends it.

// toneQ2 is whether the Q2 can play the tone: a tone file, and the firmware's screen.
func (s *Studio) toneQ2() bool { return s.ToneFile != "" && s.EQ.Has("screen") }

// toneUp is whether the screen run is up: the pid in its .up file is alive.
func (s *Studio) toneUp() bool {
	if s.ToneFile == "" {
		return false
	}
	b, err := os.ReadFile(s.ToneFile + ".up")
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 { // 0 would be the process group, which is always alive
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// toneBody is the page's tone: the freq (Hz), level (dBFS) and side (all, L or R) it shows, and the
// dBFS each side plays at with the EQ's gain in, or null for silent. A number too big for a float64
// doesn't decode, so it is refused with the rest.
type toneBody struct {
	On    bool     `json:"on"`
	Freq  float64  `json:"freq"`
	Level float64  `json:"level"`
	Side  string   `json:"side"`
	Left  *float64 `json:"left"`
	Right *float64 `json:"right"`
}

// putTone writes the tone file for the screen run; it answers whether the run is up.
func (s *Studio) putTone(rw http.ResponseWriter, r *http.Request) {
	var b toneBody
	if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&b) != nil ||
		(b.Side != "all" && b.Side != "L" && b.Side != "R") {
		refuse(rw, http.StatusBadRequest, "There's no such tone")
		return
	}
	if !s.toneQ2() {
		refuse(rw, http.StatusServiceUnavailable, "This Q2 Pod can't play a tone on the Q2: update it")
		return
	}
	on := "0"
	if b.On {
		on = "1"
	}
	text := fmt.Sprintf("on=%s\nfreq=%s\nlevel=%s\nside=%s\nleft=%s\nright=%s\n", on,
		plain(clamp(b.Freq, 20, 20000)), plain(clamp(b.Level, -60, 0)), b.Side, dbText(b.Left), dbText(b.Right))
	if err := q2.WriteFile(s.ToneFile, []byte(text)); err != nil {
		refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't play the tone: %v", err))
		return
	}
	reply(rw, http.StatusOK, map[string]any{"ok": true, "up": s.toneUp()})
}

// deleteTone asks the screen run to end, and the output goes back to the music's player.
func (s *Studio) deleteTone(rw http.ResponseWriter, r *http.Request) {
	if s.ToneFile != "" {
		if err := q2.WriteFile(s.ToneFile, []byte("quit=1\n")); err != nil {
			refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't stop the tone: %v", err))
			return
		}
	}
	reply(rw, http.StatusOK, okReply)
}

// dbText is a side's level for the tone file: %.2f within -120 to 0, or off for silent.
func dbText(db *float64) string {
	if db == nil {
		return "off"
	}
	return fmt.Sprintf("%.2f", clamp(*db, -120, 0))
}

// clamp is v kept within [lo, hi].
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// plain is v with as many digits as it needs.
func plain(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
