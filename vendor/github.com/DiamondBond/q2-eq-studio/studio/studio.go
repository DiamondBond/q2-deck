// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package studio is EQ Studio's editor, for an app to serve behind its own sign-in: the page (Page,
// web/) and its JSON API, over the firmware's live EQ (Bridge) and the card's EQ folder. EQ Studio
// serves it at its root; another card app may serve it under a prefix of its own, the page's paths
// being relative.
package studio

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/DiamondBond/q2-eq-studio/internal/q2"
)

// webFiles is the page; its tests (web/*.test.mjs) stay out.
//
//go:embed web/*.html web/*.css web/*.js web/*.svg
var webFiles embed.FS

// Page is the page's files, index.html at its root.
var Page, _ = fs.Sub(webFiles, "web")

// CSP is the page's Content-Security-Policy, but for frame-ancestors, the app's to add.
const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
	"connect-src 'self' https://squig.link https://*.squig.link; " + // squig.link's measurements, read by the page
	"base-uri 'none'; form-action 'none'"

const presetLimit = 16 << 10 // the firmware's PEQ_FILE_LIMIT

// Studio is what the API reads and writes.
type Studio struct {
	EQ       *Bridge
	Dir      string // EQ Studio's folder on the card, with presets.json.gz: there only while the card is
	Card     string // the card's mount point, its EQ folder the presets the Q2 imports
	ToneFile string // the tone file the Q2's screen run reads (tone.go); "" when the Q2 can't play a tone
}

// Routes puts the API on mux under prefix ("/", or "/eq/"): presets.json, then the rest through
// api, the app's sign-in. The page itself (Page) and the sign-in's own routes are the app's.
func (s *Studio) Routes(mux *http.ServeMux, prefix string, api func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET "+prefix+"presets.json", s.presets)
	mux.HandleFunc("GET "+prefix+"api/state", api(s.state))
	mux.HandleFunc("PUT "+prefix+"api/eq", api(s.putEQ))
	mux.HandleFunc("PUT "+prefix+"api/mode", api(s.putMode))
	mux.HandleFunc("PUT "+prefix+"api/tone", api(s.putTone))
	mux.HandleFunc("DELETE "+prefix+"api/tone", api(s.deleteTone))
	mux.HandleFunc("GET "+prefix+"api/card", api(s.cardList))
	mux.HandleFunc("GET "+prefix+"api/card/file", api(s.cardGet))
	mux.HandleFunc("PUT "+prefix+"api/card/file", api(s.cardPut))
	mux.HandleFunc("DELETE "+prefix+"api/card/file", api(s.cardDelete))
}

func reply(rw http.ResponseWriter, code int, v any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(code)
	json.NewEncoder(rw).Encode(v)
}

func refuse(rw http.ResponseWriter, code int, msg string) {
	reply(rw, code, map[string]string{"error": msg})
}

var okReply = map[string]bool{"ok": true}

// state is whether the Q2 takes the EQ live and, if it does, what it has now, and the tone.
func (s *Studio) state(rw http.ResponseWriter, r *http.Request) {
	out := map[string]any{"live": false, "mode": nil, "preset": nil, "error": nil,
		"tone": map[string]bool{"q2": s.toneQ2(), "up": s.toneUp()}}
	if s.EQ.Live() {
		out["live"] = true
		a, err := s.EQ.Ask("get")
		switch {
		case err != nil:
			out["error"] = err.Error()
		case !a.OK:
			out["error"] = a.Reason
		default:
			out["mode"], out["preset"] = a.Mode, a.Preset
		}
	}
	reply(rw, http.StatusOK, out)
}

// send asks the Q2 for body and replies with its answer: 503 when the firmware has no live EQ.
func (s *Studio) send(rw http.ResponseWriter, body string) {
	if !s.EQ.Live() {
		refuse(rw, http.StatusServiceUnavailable, "This Q2 Pod can't take an EQ from the phone: update it")
		return
	}
	a, err := s.EQ.Ask(body)
	switch {
	case err != nil:
		reply(rw, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
	case !a.OK:
		reply(rw, http.StatusOK, map[string]any{"ok": false, "error": a.Reason})
	default:
		reply(rw, http.StatusOK, map[string]any{"ok": true, "mode": a.Mode})
	}
}

// readPreset is a request's body, at most presetLimit bytes.
func readPreset(rw http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, presetLimit))
	if err != nil {
		refuse(rw, http.StatusRequestEntityTooLarge, "A preset is at most 16 KB")
		return nil, false
	}
	return b, true
}

func (s *Studio) putEQ(rw http.ResponseWriter, r *http.Request) {
	if b, good := readPreset(rw, r); good {
		s.send(rw, string(b))
	}
}

func (s *Studio) putMode(rw http.ResponseWriter, r *http.Request) {
	var body struct {
		On *bool `json:"on"`
	}
	if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&body) != nil || body.On == nil {
		refuse(rw, http.StatusBadRequest, "bad body")
		return
	}
	if *body.On {
		s.send(rw, "on")
	} else {
		s.send(rw, "off")
	}
}

// The card's EQ folder, the one the Q2's EQ page imports .txt presets from.

// cardReady is whether the card is there: EQ Studio's folder is on it, and gone while USB storage
// has the card (the mount point is then the rootfs's empty folder).
func (s *Studio) cardReady(rw http.ResponseWriter) bool {
	if _, err := os.Stat(s.Dir); err != nil {
		refuse(rw, http.StatusServiceUnavailable, "The card isn't there just now (USB storage?)")
		return false
	}
	return true
}

func (s *Studio) eqDir() string { return filepath.Join(s.Card, "EQ") }

// validName is a preset's file name the Q2 imports and the card takes: a base name ending .txt,
// none of / \ : * ? " < > | or control characters, no leading dot, at most 64 bytes.
func validName(name string) bool {
	if len(name) <= len(".txt") || len(name) > 64 || !strings.HasSuffix(name, ".txt") || name[0] == '.' ||
		!utf8.ValidString(name) || strings.ContainsAny(name, `/\:*?"<>|`) {
		return false
	}
	for _, c := range name {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}

// cardFile is the request's name= in the EQ folder, or false once refused.
func (s *Studio) cardFile(rw http.ResponseWriter, r *http.Request) (string, bool) {
	name := r.URL.Query().Get("name")
	if !validName(name) {
		refuse(rw, http.StatusBadRequest, `A name ends in .txt, without / \ : * ? " < > | or a dot first`)
		return "", false
	}
	if !s.cardReady(rw) {
		return "", false
	}
	return filepath.Join(s.eqDir(), name), true
}

func (s *Studio) cardList(rw http.ResponseWriter, r *http.Request) {
	if !s.cardReady(rw) {
		return
	}
	type file struct {
		Name  string `json:"name"`
		File  string `json:"file"`
		Size  int64  `json:"size"`
		MTime int64  `json:"mtime"`
	}
	files := []file{}
	des, err := os.ReadDir(s.eqDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't read the EQ folder: %v", err))
		return
	}
	for _, d := range des {
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || !validName(d.Name()) {
			continue
		}
		files = append(files, file{strings.TrimSuffix(d.Name(), ".txt"), d.Name(), info.Size(), info.ModTime().Unix()})
	}
	sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
	reply(rw, http.StatusOK, map[string]any{"files": files})
}

func (s *Studio) cardGet(rw http.ResponseWriter, r *http.Request) {
	path, good := s.cardFile(rw, r)
	if !good {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		refuse(rw, http.StatusNotFound, "That preset isn't on the card")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		refuse(rw, http.StatusNotFound, "That preset isn't on the card")
		return
	}
	rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	http.ServeContent(rw, r, "", info.ModTime(), f)
}

func (s *Studio) cardPut(rw http.ResponseWriter, r *http.Request) {
	path, good := s.cardFile(rw, r)
	if !good {
		return
	}
	b, good := readPreset(rw, r)
	if !good {
		return
	}
	if err := os.MkdirAll(s.eqDir(), 0o755); err != nil {
		refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't make the EQ folder: %v", err))
		return
	}
	if _, err := os.Lstat(path); err == nil && r.URL.Query().Get("replace") != "1" {
		refuse(rw, http.StatusConflict, "There's a preset with that name on the card")
		return
	}
	if err := q2.WriteFile(path, b); err != nil {
		refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't save it: %v", err))
		return
	}
	reply(rw, http.StatusOK, okReply)
}

func (s *Studio) cardDelete(rw http.ResponseWriter, r *http.Request) {
	path, good := s.cardFile(rw, r)
	if !good {
		return
	}
	if err := os.Remove(path); errors.Is(err, fs.ErrNotExist) {
		refuse(rw, http.StatusNotFound, "That preset isn't on the card")
		return
	} else if err != nil {
		refuse(rw, http.StatusInternalServerError, fmt.Sprintf("Couldn't delete it: %v", err))
		return
	}
	reply(rw, http.StatusOK, okReply)
}

// presets is the AutoEq catalogue, presets.json as Theme Studio has it, sent as the card holds it,
// gzipped, for the phone to keep: its ETag changes with the file.
func (s *Studio) presets(rw http.ResponseWriter, r *http.Request) {
	if !s.cardReady(rw) {
		return
	}
	f, err := os.Open(filepath.Join(s.Dir, "presets.json.gz"))
	if err != nil {
		refuse(rw, http.StatusNotFound, "The AutoEq presets aren't on the card")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		refuse(rw, http.StatusNotFound, "The AutoEq presets aren't on the card")
		return
	}
	h := rw.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Encoding", "gzip")
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	http.ServeContent(rw, r, "", info.ModTime(), f)
}
