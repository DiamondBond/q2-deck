// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"fmt"

	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
)

// device answers the Q2's page (Q2SPOT/1): a row that shows the QR code again, the library's state,
// and a word when the firmware can't take the phone's commands. "refresh" asks again every 2 s, so a
// Wi-Fi link and the scan's progress show.
func (a *app) device(req q2spot.Request) q2spot.Reply {
	a.touch(false)
	if req.Op != "menu" {
		return q2spot.Fail(q2spot.Unsupported, "Update Deck on the card")
	}
	a.mu.Lock()
	addr, pin := a.addr, a.set.PIN
	a.mu.Unlock()
	open := q2spot.Row{Kind: "remote", Title: "Open on Your Phone",
		Subtitle: "http://" + addr + " · PIN " + pin[:3] + " " + pin[3:]}
	if addr == "" {
		open.Subtitle = "Connect the Q2 to Wi-Fi first"
	}
	rows := []q2spot.Row{open, {Kind: "info", Title: "Library", Subtitle: librarySummary(a.lib)}}
	if !a.bridge.Capable() {
		rows = append(rows, q2spot.Row{Kind: "info", Title: "No player control",
			Subtitle: "Update Q2 Pod to play from the phone"})
	}
	return q2spot.Reply{Message: "refresh", Rows: rows}
}

// librarySummary is the library row's text: its size, or the scan's progress.
func librarySummary(l *library.Library) string {
	p, x := l.Progress(), l.Index()
	switch {
	case p.State == library.None:
		return "The card isn't there"
	case p.State == library.Scanning && p.Total > 0:
		return fmt.Sprintf("Reading the card… %d%%", p.Scanned*100/p.Total)
	case p.State == library.Scanning && len(x.Tracks) == 0:
		return "Reading the card…"
	}
	return count(len(x.Tracks), "song") + " · " + count(len(x.Albums), "album")
}

// count is n and noun, "1,987 songs", "1 album".
func count(n int, noun string) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n != 1 {
		noun += "s"
	}
	return s + " " + noun
}
