// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/lyrics"
	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/screen"
	"github.com/DiamondBond/q2-deck/internal/tags"
)

const maxList = 5000 // the firmware's .list holds at most this many songs

func (w *web) info(rw http.ResponseWriter, r *http.Request) {
	reply(rw, http.StatusOK, map[string]any{"name": name, "version": version, "player": w.a.bridge.Capable(),
		"screen": w.a.screenReady(), "library": w.a.libraryState()})
}

// cmdBody is /api/cmd's request: an op and the fields it takes.
type cmdBody struct {
	Op     string   `json:"op"`
	Ms     *int     `json:"ms"`
	Level  *int     `json:"level"`
	Mode   *int     `json:"mode"`
	On     *bool    `json:"on"`
	Index  *int     `json:"index"`
	Tracks []string `json:"tracks"`
	Start  int      `json:"start"`
	Where  string   `json:"where"`
	Name   string   `json:"name"`
	Action string   `json:"action"`
	Ticks  int      `json:"ticks"`
	Phase  string   `json:"phase"`
	X      *int     `json:"x"`
	Y      *int     `json:"y"`
}

// command is body as a firmware request, or the sentence that refuses it.
func (a *app) command(body cmdBody) (player.Command, string) {
	in := func(p *int, lo, hi int, field string) (int, string) {
		if p == nil || *p < lo || *p > hi {
			return 0, fmt.Sprintf("%s is %d to %d", field, lo, hi)
		}
		return *p, ""
	}
	line := func(op string, n int) player.Command { return player.Command{Line: fmt.Sprintf("%s %d", op, n)} }
	switch body.Op {
	case "play", "pause", "toggle", "next", "prev":
		if body.Op == "play" && body.Tracks != nil {
			paths, start := a.paths(body.Tracks, body.Start)
			if len(paths) == 0 {
				return player.Command{}, "None of those songs are on the card"
			}
			return player.Command{Line: fmt.Sprintf("load %d", start), List: paths}, ""
		}
		return player.Command{Line: body.Op}, ""
	case "insert":
		if body.Where != "next" && body.Where != "end" {
			return player.Command{}, "where is next or end"
		}
		paths, _ := a.paths(body.Tracks, 0)
		if len(paths) == 0 {
			return player.Command{}, "None of those songs are on the card"
		}
		return player.Command{Line: "insert " + body.Where, List: paths}, ""
	case "seek":
		ms, bad := in(body.Ms, 0, 1<<30, "ms")
		c := line("seek", ms)
		c.Latest = "seek"
		return c, bad
	case "volume":
		v, bad := in(body.Level, 0, 100, "level")
		c := line("volume", v)
		c.Latest = "volume"
		return c, bad
	case "shuffle":
		v, bad := in(body.Mode, 0, 4, "mode")
		return line("shuffle", v), bad
	case "repeat":
		v, bad := in(body.Mode, 0, 5, "mode")
		return line("repeat", v), bad
	case "heart":
		if body.On == nil {
			return player.Command{}, "on is true or false"
		}
		if *body.On {
			return line("heart", 1), ""
		}
		return line("heart", 0), ""
	case "jump", "playNext", "remove":
		i, bad := in(body.Index, 0, 1<<20, "index")
		return line(strings.ToLower(body.Op), i), bad
	case "key":
		switch body.Name {
		case "centre", "return", "play", "next", "prev":
		default:
			return player.Command{}, "name is centre, return, play, next or prev"
		}
		switch body.Action {
		case "":
			return player.Command{Line: "key " + body.Name, Input: true}, ""
		case "down", "up":
			return player.Command{Line: "key " + body.Name + " " + body.Action, Input: true}, ""
		}
		return player.Command{}, "action is down or up"
	case "wheel":
		if body.Ticks == 0 || body.Ticks < -player.MaxTicks || body.Ticks > player.MaxTicks {
			return player.Command{}, "ticks is -50 to 50, not 0"
		}
		return player.Wheel(body.Ticks), ""
	case "touch":
		x, bad := in(body.X, 0, screen.W-1, "x")
		if bad != "" {
			return player.Command{}, bad
		}
		y, bad := in(body.Y, 0, screen.H-1, "y")
		if bad != "" {
			return player.Command{}, bad
		}
		c := player.Command{Line: fmt.Sprintf("touch %s %d %d", body.Phase, x, y), Input: true}
		switch body.Phase {
		case "m":
			c.Latest = "touch m" // only a gesture's latest move matters
		case "d", "u":
		default:
			return player.Command{}, "phase is d, m or u"
		}
		return c, ""
	case "wake":
		return player.Command{Line: "wake", Input: true}, ""
	}
	return player.Command{}, "Unknown op"
}

// paths are the songs ids name, as paths from the card's root, at most maxList, those not in the
// library left out; start, an index into ids, becomes an index into them.
func (a *app) paths(ids []string, start int) ([]string, int) {
	x := a.lib.Index()
	var out []string
	at := 0
	for i, id := range ids {
		if len(out) == maxList {
			break
		}
		if i == start {
			at = len(out)
		}
		if t, ok := x.Track(id); ok {
			out = append(out, t.Path)
		}
	}
	if at >= len(out) {
		at = max(len(out)-1, 0)
	}
	return out, at
}

// cmd sends a command to the Q2 and answers once it has taken it, with the state's version then.
func (w *web) cmd(rw http.ResponseWriter, r *http.Request) {
	var body cmdBody
	if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&body); err != nil {
		refuse(rw, http.StatusBadRequest, "bad body")
		return
	}
	c, bad := w.a.command(body)
	if bad != "" {
		refuse(rw, http.StatusBadRequest, bad)
		return
	}
	if reason := w.a.send(c); reason != "" {
		reply(rw, http.StatusOK, map[string]any{"ok": false, "error": reason})
		return
	}
	reply(rw, http.StatusOK, map[string]any{"ok": true, "v": w.a.hub.Version()})
}

// Both remotes go through the same firmware checks and the same queue of requests.
func (a *app) send(c player.Command) string {
	a.touch(true)
	if c.Input && !a.bridge.Has("input") {
		return "Update Q2 Pod to drive its screen from the phone"
	}
	if !a.bridge.Capable() {
		return "Update Q2 Pod to play from the phone"
	}
	answer := a.bridge.Do(c)
	if answer.OK {
		return ""
	}
	if answer.Error == "" {
		return player.ErrNoAnswer.Error()
	}
	return answer.Error
}

type queueItem struct {
	I      int     `json:"i"`
	ID     *string `json:"id"`
	Title  string  `json:"title"`
	Artist string  `json:"artist"`
	Album  string  `json:"album"`
	Ms     int     `json:"ms"`
	Art    *string `json:"art"`
}

// artURL is the picture for t, its album's or its own; nil for none.
func artURL(x *library.Index, t *library.Track) *string {
	if al := x.AlbumOf(t); al.Art() {
		return ptr("/api/art/album/" + al.ID)
	}
	if t.HasArt {
		return ptr("/api/art/track/" + t.ID)
	}
	return nil
}

// queue is the firmware's queue, each song the library's where it has it.
func (w *web) queue(rw http.ResponseWriter, r *http.Request) {
	q, snap, x := w.a.bridge.Queue(), w.a.bridge.Snapshot(), w.a.lib.Index()
	items := make([]queueItem, len(q.Items))
	for i, it := range q.Items {
		qi := queueItem{I: i, Title: it.Title, Artist: it.Artist, Album: it.Album}
		rel, _ := player.Rel(it.Path)
		if t, ok := x.TrackAt(rel); ok && it.CueStart == 0 && it.CueEnd == 0 {
			qi.ID, qi.Title, qi.Album, qi.Ms, qi.Art = ptr(t.ID), t.Title, t.Album, t.Ms, artURL(x, t)
			if qi.Artist = t.Artist; qi.Artist == "" {
				qi.Artist = x.AlbumOf(t).Artist
			}
		} else if ok {
			qi.ID, qi.Art, qi.Ms = ptr(t.ID), artURL(x, t), it.CueEnd-it.CueStart
		}
		if qi.Title == "" {
			qi.Title = strings.TrimSuffix(path.Base(it.Path), path.Ext(it.Path))
		}
		items[i] = qi
	}
	reply(rw, http.StatusOK, map[string]any{"hash": q.Hash, "pos": snap.Pos, "count": q.Total, "items": items})
}

// library is the whole index, gzipped as built; a browser without gzip gets it unpacked.
func (w *web) library(rw http.ResponseWriter, r *http.Request) {
	x := w.a.lib.Index()
	h := rw.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", x.ETag)
	h.Add("Vary", "Accept-Encoding")
	if m := r.Header.Get("If-None-Match"); m != "" && etagMatch(m, x.ETag) {
		rw.WriteHeader(http.StatusNotModified)
		return
	}
	if !acceptsGzip(r) {
		writeGunzipped(rw, x.GZ)
		return
	}
	h.Set("Content-Encoding", "gzip")
	h.Set("Content-Length", fmt.Sprint(len(x.GZ)))
	rw.Write(x.GZ)
}

func (w *web) rescan(rw http.ResponseWriter, r *http.Request) {
	w.a.lib.Rescan()
	reply(rw, http.StatusOK, map[string]bool{"ok": true})
}

// local is a path from the card's root as a path on this machine.
func (w *web) local(rel string) string { return filepath.Join(w.a.opts.card, filepath.FromSlash(rel)) }

// lyrics are the .lrc beside the song, else its lyrics tag.
func (w *web) lyrics(rw http.ResponseWriter, r *http.Request) {
	t, ok := w.a.lib.Index().Track(r.PathValue("id"))
	if !ok {
		refuse(rw, http.StatusNotFound, "That song isn't in the library")
		return
	}
	var text string
	base := strings.TrimSuffix(t.Path, path.Ext(t.Path))
	for _, ext := range []string{".lrc", ".LRC", ".Lrc"} {
		if b, err := readSmall(w.local(base+ext), 1<<20); err == nil {
			text = string(b)
			break
		}
	}
	if text == "" {
		text, _ = tags.ReadLyrics(w.local(t.Path))
	}
	l := lyrics.Parse(text)
	if l == nil {
		l = &lyrics.Lyrics{Lines: []lyrics.Line{}}
	}
	reply(rw, http.StatusOK, l)
}

// readSmall reads a file of at most limit bytes.
func readSmall(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrNotExist
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// cleanRel is a ?path= as a folder path from the card's root ("" the root); false for one that
// leaves it.
func cleanRel(p string) (string, bool) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", true
	}
	c := path.Clean(p)
	if c != p || c == ".." || strings.HasPrefix(c, "../") || strings.Contains(p, "\\") {
		return "", false
	}
	return c, true
}

type folderDir struct {
	Name string  `json:"name"`
	Path string  `json:"path"`
	Art  *string `json:"art"`
}

func (w *web) folders(rw http.ResponseWriter, r *http.Request) {
	rel, ok := cleanRel(r.URL.Query().Get("path"))
	if !ok {
		refuse(rw, http.StatusBadRequest, "That isn't a folder on the card")
		return
	}
	x := w.a.lib.Index()
	f, ok := x.Folder(rel)
	if !ok {
		refuse(rw, http.StatusNotFound, "There's no music in that folder")
		return
	}
	dirs := make([]folderDir, len(f.Dirs))
	for i, d := range f.Dirs {
		dirs[i] = folderDir{Name: path.Base(d), Path: d}
		if sub, _ := x.Folder(d); sub.Art() {
			dirs[i].Art = ptr("/api/art/folder?path=" + url.QueryEscape(d))
		}
	}
	tracks := make([]string, len(f.Tracks))
	for i, t := range f.Tracks {
		tracks[i] = x.Tracks[t].ID
	}
	reply(rw, http.StatusOK, map[string]any{"path": rel, "dirs": dirs, "tracks": tracks})
}

func (w *web) playlists(rw http.ResponseWriter, r *http.Request) {
	type item struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	x := w.a.lib.Index()
	out := make([]item, len(x.Playlists))
	for i, p := range x.Playlists {
		out[i] = item{p.ID, p.Name, len(p.Tracks)}
	}
	reply(rw, http.StatusOK, map[string]any{"playlists": out})
}

func (w *web) playlist(rw http.ResponseWriter, r *http.Request) {
	x := w.a.lib.Index()
	p, ok := x.Playlist(r.PathValue("id"))
	if !ok {
		refuse(rw, http.StatusNotFound, "That playlist isn't on the card")
		return
	}
	tracks := make([]string, len(p.Tracks))
	for i, t := range p.Tracks {
		tracks[i] = x.Tracks[t].ID
	}
	reply(rw, http.StatusOK, map[string]any{"id": p.ID, "name": p.Name, "tracks": tracks})
}
