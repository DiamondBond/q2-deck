// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"fmt"

	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
)

// device answers the Q2's page (Q2SPOT/1): a row that shows the QR code again, Start with Wi-Fi
// and, with it on, Keep Wi-Fi On where the firmware can (home.go), the library's state, and a word
// when the firmware can't take the phone's commands. "refresh" asks again every 2 s, so a Wi-Fi link and the scan's progress show.
func (a *app) device(req q2spot.Request) q2spot.Reply {
	a.touch(false)
	switch req.Op {
	case "menu":
	case "bluetooth":
		if !a.bluetoothCapable() {
			return q2spot.Fail(q2spot.Unsupported, "Update Q2 Pod for Bluetooth control")
		}
		if a.bt.Toggle() {
			return q2spot.Reply{Message: "Use the Bluetooth code shown here"}
		}
		return q2spot.Reply{Message: "Bluetooth remote off"}
	case "wifi":
		a.mu.Lock()
		on := !a.set.WiFi
		a.mu.Unlock()
		if err := a.setWiFi(on); err != nil {
			return q2spot.Fail(q2spot.Error, "The card couldn't be written")
		}
		if on {
			return q2spot.Reply{Message: "Deck starts when the Q2 joins Wi-Fi"}
		}
		return q2spot.Reply{Message: "Deck starts from Apps, and stops when unused"}
	case "wifihold":
		a.mu.Lock()
		on := !a.set.KeepWiFi
		a.mu.Unlock()
		if err := a.setKeepWiFi(on); err != nil {
			return q2spot.Fail(q2spot.Error, "The card couldn't be written")
		}
		if on {
			return q2spot.Reply{Message: "Smart Wi-Fi leaves Wi-Fi on while Deck runs"}
		}
		return q2spot.Reply{Message: "Smart Wi-Fi can turn Wi-Fi off, and Deck with it"}
	default:
		return q2spot.Fail(q2spot.Unsupported, "Update Deck on the card")
	}
	a.mu.Lock()
	link, pin := a.link, a.set.PIN
	a.mu.Unlock()
	open := q2spot.Row{Kind: "remote", Title: "Open on Your Phone",
		Subtitle: link + " · PIN " + pin[:3] + " " + pin[3:]}
	if link == "" {
		open.Subtitle = "Connect the Q2 to Wi-Fi first"
	}
	rows := []q2spot.Row{open}
	if a.bluetoothCapable() {
		if link == "" {
			rows[0].Subtitle = "Wi-Fi off · Use Bluetooth Remote below"
		}
		on, detail := a.bt.Status()
		rows = append(rows, toggle(a.bridge.Has("switch"), "bluetooth", "Bluetooth Remote", on))
		if on {
			rows = append(rows, q2spot.Row{Kind: "info", Title: detail})
		}
	}
	if a.bridge.Has("wifi") {
		a.mu.Lock()
		on, keep := a.set.WiFi, a.set.KeepWiFi
		a.mu.Unlock()
		rows = append(rows, toggle(a.bridge.Has("switch"), "wifi", "Start with Wi-Fi", on))
		if on && a.bridge.Has("wifihold") {
			rows = append(rows, toggle(a.bridge.Has("switch"), "wifihold", "Keep Wi-Fi On", keep))
		}
	}
	rows = append(rows, q2spot.Row{Kind: "info", Title: "Library", Subtitle: librarySummary(a.lib)})
	if !a.bridge.Capable() {
		rows = append(rows, q2spot.Row{Kind: "info", Title: "No player control",
			Subtitle: "Update Q2 Pod to play from the phone"})
	}
	return q2spot.Reply{Message: "refresh", Rows: rows}
}

// toggle is an on/off row: a switch where the firmware draws them (caps: switch), else an action row
// whose subtitle says On or Off.
func toggle(switches bool, uri, title string, on bool) q2spot.Row {
	if switches {
		state := "off"
		if on {
			state = "on"
		}
		return q2spot.Row{Kind: "switch", URI: uri, Title: title, Subtitle: state}
	}
	state := "Off"
	if on {
		state = "On"
	}
	return q2spot.Row{Kind: "action", URI: uri, Title: title, Subtitle: state}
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
