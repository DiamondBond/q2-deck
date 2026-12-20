// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/DiamondBond/q2-deck/internal/q2spot"
)

func (a *app) bluetoothCapable() bool {
	return a.bridge.Has("bt") && a.bridge.Capable()
}

// A single short write, even at the minimum ATT MTU. Only playback controls are available.
// Parse into the web remote's request, never pass a phone's text through to the firmware.
func (a *app) bluetoothCommand(line string) string {
	const invalid = "Unknown Bluetooth command"
	op, arg, has := strings.Cut(line, " ")
	body := cmdBody{Op: op}
	switch op {
	case "play", "pause", "toggle", "prev", "next":
		if has {
			return invalid
		}
	case "volume", "seek", "shuffle", "repeat", "heart":
		n, err := strconv.Atoi(arg)
		if err != nil || strconv.Itoa(n) != arg || n < 0 {
			return invalid
		}
		switch op {
		case "volume":
			body.Level = &n
		case "seek":
			body.Ms = &n
		case "shuffle", "repeat":
			body.Mode = &n
		case "heart":
			if n > 1 {
				return invalid
			}
			on := n == 1
			body.On = &on
		}
	default:
		return invalid
	}
	cmd, bad := a.command(body)
	if bad != "" {
		return bad
	}
	return a.send(cmd)
}

// A characteristic holds at most 512 bytes, including JSON escaping. Trim long tags on a
// character boundary, keeping the same names, timing and maximum volume as the full player.
func (a *app) bluetoothState(message string) []byte {
	a.touch(false)
	s, x := a.bridge.Snapshot(), a.lib.Index()
	if !s.Present || !a.bridge.Capable() {
		return []byte(`{"ready":false}`)
	}
	t := playingTrack(s, x)
	pb := playbackOf(s, t, time.Now())
	var title, artist, album string
	if track := trackOf(s, t, x); track != nil {
		title, artist, album = track.Title, track.Artist, track.Album
	}
	maximum := s.MaxVolume
	if maximum <= 0 {
		maximum = 100
	}
	for limit := 96; limit > 0; limit /= 2 {
		data, _ := json.Marshal(map[string]any{
			"ready": true, "status": q2spot.Cut(pb.Status, 8), "posMs": pb.PosMs, "lenMs": pb.LenMs,
			"title": q2spot.Cut(title, limit), "artist": q2spot.Cut(artist, limit), "album": q2spot.Cut(album, limit),
			"volume": s.Volume, "max": maximum, "output": q2spot.Cut(s.Output, 9),
			"shuffle": s.Shuffle, "repeat": s.Repeat, "heart": s.Heart, "error": q2spot.Cut(message, limit),
		})
		if len(data) <= 512 {
			return data
		}
	}
	return []byte(`{"ready":false}`)
}
