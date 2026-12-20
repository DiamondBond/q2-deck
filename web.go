// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond
// The sign-in follows q2-filebrowser's (github.com/group-a-study/q2-filebrowser, MIT).

package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DiamondBond/q2-eq-studio/studio"
)

const cookieName = "q2deck"

// web is the page (web/) and a JSON API (docs/api.md) behind the key the QR code carries (or the
// PIN on the Q2's screen), kept in a cookie. A change must carry X-Q2: 1, which a page elsewhere
// can't send here without asking first, and the cookie is SameSite=Strict.
type web struct {
	a     *app
	files *pageFiles

	mu      sync.Mutex
	fails   int
	lockout time.Time
}

func newWeb(a *app) http.Handler {
	w := &web{a: a, files: loadPage(a.opts.web, deckPage)}
	mux := http.NewServeMux()
	mux.HandleFunc("/", w.page)
	mux.HandleFunc("GET /manifest.webmanifest", w.manifest)
	mux.HandleFunc("GET /api/hello", w.hello)
	mux.HandleFunc("GET /api/home", w.api(w.home))
	mux.HandleFunc("POST /api/home", w.api(w.setHome))
	mux.HandleFunc("GET /api/home/qr", w.api(w.homeQR))
	mux.HandleFunc("POST /api/login", w.login)
	mux.HandleFunc("GET /api/info", w.api(w.info))
	mux.HandleFunc("GET /api/events", w.api(w.events))
	mux.HandleFunc("POST /api/cmd", w.api(w.cmd))
	mux.HandleFunc("GET /api/queue", w.api(w.queue))
	mux.HandleFunc("GET /api/screen", w.api(w.screen))
	mux.HandleFunc("GET /api/library", w.api(w.library))
	mux.HandleFunc("POST /api/library/rescan", w.api(w.rescan))
	mux.HandleFunc("GET /api/mixes", w.api(w.mixes))
	mux.HandleFunc("POST /api/mix", w.api(w.mix))
	mux.HandleFunc("GET /api/art/album/{id}", w.api(w.albumArt))
	mux.HandleFunc("GET /api/art/track/{id}", w.api(w.trackArt))
	mux.HandleFunc("GET /api/art/folder", w.api(w.folderArt))
	mux.HandleFunc("GET /api/lyrics/{id}", w.api(w.lyrics))
	mux.HandleFunc("GET /api/folders", w.api(w.folders))
	mux.HandleFunc("GET /api/playlists", w.api(w.playlists))
	mux.HandleFunc("GET /api/playlists/{id}", w.api(w.playlist))
	mux.HandleFunc("/api/", w.api(func(rw http.ResponseWriter, r *http.Request) {
		refuse(rw, http.StatusNotFound, "There's no such request")
	}))
	mux.HandleFunc("GET /api/eq", w.api(func(rw http.ResponseWriter, r *http.Request) {
		reply(rw, http.StatusOK, map[string]bool{"installed": w.eqDir() != ""})
	}))
	mux.Handle("/eq/", w.eq())
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.a.cameThroughTailnet(r)
		h := rw.Header()
		h.Set("Content-Security-Policy", w.csp())
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(rw, r)
	})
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

func (w *web) authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	return err == nil && w.isKey(c.Value)
}

func (w *web) isKey(k string) bool {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return subtle.ConstantTimeCompare([]byte(k), []byte(w.a.set.Key)) == 1
}

func (w *web) setCookie(rw http.ResponseWriter) {
	w.a.mu.Lock()
	key := w.a.set.Key
	w.a.mu.Unlock()
	http.SetCookie(rw, &http.Cookie{Name: cookieName, Value: key, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: 400 * 24 * 3600})
}

// page is web/, index.html at /; /?k=<key>, the QR code's address, signs the page in.
func (w *web) page(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		refuse(rw, http.StatusMethodNotAllowed, "bad request")
		return
	}
	if r.URL.Path == "/" {
		w.a.touch(false)
		if k := r.URL.Query().Get("k"); k != "" {
			if w.isKey(k) {
				w.setCookie(rw)
			}
			http.Redirect(rw, r, "/", http.StatusFound)
			return
		}
	}
	w.files.serve(rw, r)
}

// login takes the Q2's PIN; ten wrong ones lock it for a minute.
func (w *web) login(rw http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Q2") != "1" {
		refuse(rw, http.StatusBadRequest, "bad request")
		return
	}
	w.a.touch(false)
	var body struct{ PIN string }
	json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&body)
	w.a.mu.Lock()
	pin := w.a.set.PIN
	w.a.mu.Unlock()
	w.mu.Lock()
	locked := time.Now().Before(w.lockout)
	good := !locked && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.PIN)), []byte(pin)) == 1
	if good {
		w.fails = 0
	} else if !locked {
		if w.fails++; w.fails >= 10 {
			w.fails, w.lockout = 0, time.Now().Add(time.Minute)
		}
	}
	w.mu.Unlock()
	switch {
	case locked:
		refuse(rw, http.StatusTooManyRequests, "Too many tries. Wait a minute.")
	case !good:
		refuse(rw, http.StatusForbidden, "That's not the PIN on the Q2's screen.")
	default:
		w.setCookie(rw)
		reply(rw, http.StatusOK, map[string]bool{"ok": true})
	}
}

// api is h for a signed-in page; a change without X-Q2: 1 is refused.
func (w *web) api(h http.HandlerFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Q2") != "1" {
			refuse(rw, http.StatusBadRequest, "bad request")
			return
		}
		if !w.authed(r) {
			refuse(rw, http.StatusUnauthorized, "sign in")
			return
		}
		w.a.touch(false)
		h(rw, r)
	}
}

// Look again on each request. The Store can move either app while Deck is running.
func (a *app) appDir(id string) string {
	dir := filepath.Join(a.opts.card, ".q2", "apps", id)
	if info, err := os.Stat(filepath.Join(dir, "q2-"+id)); err == nil && info.Mode().IsRegular() {
		b, _ := readSmall(filepath.Join(dir, "q2app"), 510)
		for _, line := range strings.Split(string(b), "\n") {
			if strings.TrimSuffix(line, "\r") == "relocatable=1" {
				return dir
			}
		}
	}
	return filepath.Join(a.opts.card, "."+id)
}

func (w *web) eqDir() string {
	dir := w.a.appDir("eq-studio")
	if info, err := os.Stat(filepath.Join(dir, "q2-eq-studio")); err == nil && info.Mode().IsRegular() {
		return dir
	}
	return ""
}

// eq is EQ Studio's editor under /eq/ (docs/api.md), there only while EQ Studio is installed: its
// page, its API behind Deck's sign-in, and Deck's PIN for its sign-in screen. The presets are EQ
// Studio's own presets.json.gz, and the card's EQ folder is the one EQ Studio and the Q2 use.
func (w *web) eq() http.Handler {
	// Each handler keeps its own presets directory, also during concurrent requests.
	old := filepath.Join(w.a.opts.card, ".eq-studio")
	root := w.eqHandler(old)
	moved := w.eqHandler(filepath.Join(w.a.opts.card, ".q2", "apps", "eq-studio"))
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		dir := w.eqDir()
		if dir == "" {
			refuse(rw, http.StatusNotFound, "There's no such request")
			return
		}
		// The page reads squig.link itself, and shows in Deck's own page, in a frame.
		rw.Header().Set("Content-Security-Policy", studio.CSP+"; frame-ancestors 'self'")
		rw.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if dir == old {
			root.ServeHTTP(rw, r)
		} else {
			moved.ServeHTTP(rw, r)
		}
	})
}

func (w *web) eqHandler(dir string) http.Handler {
	// The tone file is EQ Studio's: its own binary is the Q2's Tone Generator screen that reads it.
	s := &studio.Studio{EQ: w.a.eq, Dir: dir, Card: w.a.opts.card,
		ToneFile: filepath.Join(w.a.opts.tmp, "q2-eq-studio.tone")}
	page := sync.OnceValue(func() *pageFiles { return loadPage("", studio.Page) }) // read once it's asked for
	mux := http.NewServeMux()
	mux.Handle("GET /eq/", http.StripPrefix("/eq", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		page().serve(rw, r)
	})))
	mux.HandleFunc("POST /eq/api/login", w.login)
	s.Routes(mux, "/eq/", func(h http.HandlerFunc) http.HandlerFunc {
		return w.api(func(rw http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				w.a.touch(true) // an EQ set holds standby off, as a command does
			}
			h(rw, r)
		})
	})
	return mux
}
