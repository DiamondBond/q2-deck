// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
	"github.com/DiamondBond/q2-deck/internal/screen"
)

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(to), 0o755)
	os.WriteFile(to, b, 0o644)
}

// testApp is an app on a card of its own (the test songs, one album in two folders) and a /tmp of its own,
// running, with the simulator as its firmware when sim; the library is read before it returns.
func testApp(t *testing.T, sim bool) (*app, http.Handler) {
	root := t.TempDir()
	o := options{card: filepath.Join(root, "mmc"), tmp: filepath.Join(root, "tmp"), sim: sim}
	o.dir = filepath.Join(o.card, ".deck")
	os.MkdirAll(o.dir, 0o755)
	os.MkdirAll(o.tmp, 0o755)
	td := "internal/tags/testdata/"
	copyFile(t, td+"song.flac", filepath.Join(o.card, "Band/Album/01 Song.flac"))
	copyFile(t, td+"song-v23.mp3", filepath.Join(o.card, "Band/Album/02 Song.mp3"))
	copyFile(t, td+"song.ogg", filepath.Join(o.card, "Other/x.ogg"))
	os.WriteFile(filepath.Join(o.card, "Band/Album/01 Song.lrc"), []byte("[00:01.00]Hello\n"), 0o644)
	q2.Card = o.card
	a := newApp(o)
	a.bridge.Wait = time.Second
	a.goRun(a.lib.Run)
	a.goRun(a.bridge.Run)
	a.goRun(a.art.Run)
	if a.sim != nil {
		a.goRun(a.sim.Run)
	}
	t.Cleanup(func() { a.shutdown(); a.wg.Wait() })
	for end := time.Now().Add(5 * time.Second); a.lib.Progress().State != library.Ready; {
		if time.Now().After(end) {
			t.Fatal("no library")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return a, newWeb(a)
}

// do sends a request to h, with the cookie if signed in.
func do(h http.Handler, method, url, body string, signedIn *http.Cookie, xq2 bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	if signedIn != nil {
		r.AddCookie(signedIn)
	}
	if xq2 {
		r.Header.Set("X-Q2", "1")
	}
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	return rw
}

func cookie(rw *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rw.Result().Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	return nil
}

func signedIn(a *app) *http.Cookie { return &http.Cookie{Name: cookieName, Value: a.set.Key} }

func TestSignIn(t *testing.T) {
	a, h := testApp(t, false)
	if b := loadSettings(a.opts.dir, "another"); b != a.set || b.Host != "q2deck" {
		t.Fatalf("key, PIN and name not kept: %+v", b)
	}
	if rw := do(h, "GET", "/?k=WRONGKEY2345", "", nil, false); rw.Code != 302 || cookie(rw) != nil {
		t.Fatalf("wrong key: %d", rw.Code)
	}
	rw := do(h, "GET", "/?k="+a.set.Key, "", nil, false)
	c := cookie(rw)
	if rw.Code != 302 || c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("key: %d %+v", rw.Code, c)
	}
	if rw := do(h, "GET", "/api/info", "", nil, false); rw.Code != 401 || rw.Body.String() != `{"error":"sign in"}`+"\n" {
		t.Fatalf("no cookie: %d %s", rw.Code, rw.Body)
	}
	if rw := do(h, "GET", "/api/info", "", c, false); rw.Code != 200 || !strings.Contains(rw.Body.String(), `"player":false`) {
		t.Fatalf("info: %d %s", rw.Code, rw.Body)
	}
	if rw := do(h, "POST", "/api/cmd", `{"op":"play"}`, c, false); rw.Code != 400 {
		t.Fatalf("no X-Q2: %d", rw.Code)
	}
	if rw := do(h, "POST", "/api/cmd", `{"op":"play"}`, c, true); !strings.Contains(rw.Body.String(), "Update Q2 Pod") {
		t.Fatalf("no player: %s", rw.Body)
	}
	if rw := do(h, "POST", "/api/login", `{"pin":"`+a.set.PIN+`"}`, nil, true); rw.Code != 200 || cookie(rw) == nil {
		t.Fatalf("PIN: %d", rw.Code)
	}
	for i := 0; i < 10; i++ {
		if rw := do(h, "POST", "/api/login", `{"pin":"x"}`, nil, true); rw.Code != 403 {
			t.Fatalf("wrong PIN %d: %d", i, rw.Code)
		}
	}
	if rw := do(h, "POST", "/api/login", `{"pin":"`+a.set.PIN+`"}`, nil, true); rw.Code != 429 || cookie(rw) != nil {
		t.Fatalf("locked: %d", rw.Code)
	}
	rw = do(h, "GET", "/", "", nil, false)
	if p := rw.Header().Get("Content-Security-Policy"); rw.Code != 200 || !strings.Contains(p, "connect-src 'self' http://*:") ||
		!strings.Contains(p, "media-src blob:") || !strings.HasPrefix(p, "default-src 'none'; script-src 'self';") || rw.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("page: %d %v", rw.Code, rw.Header())
	}
}

func TestPage(t *testing.T) {
	_, h := testApp(t, false)
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Header().Get("Content-Encoding") != "gzip" || rw.Header().Get("ETag") == "" {
		t.Fatalf("%v", rw.Header())
	}
	zr, _ := gzip.NewReader(rw.Body)
	if b, _ := io.ReadAll(zr); !strings.Contains(string(b), "<html") {
		t.Fatal("not the page")
	}
	r.Header.Set("If-None-Match", rw.Header().Get("ETag"))
	rw = httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != 304 {
		t.Fatal(rw.Code)
	}
	if rw := do(h, "GET", "/nope.js", "", nil, false); rw.Code != 404 {
		t.Fatal(rw.Code)
	}
	if rw := do(h, "POST", "/", "", nil, true); rw.Code != 405 {
		t.Fatal(rw.Code)
	}
}

func TestLibraryAPI(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	r := httptest.NewRequest("GET", "/api/library", nil)
	r.AddCookie(c)
	r.Header.Set("Accept-Encoding", "gzip")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	etag := rw.Header().Get("ETag")
	if rw.Code != 200 || rw.Header().Get("Content-Encoding") != "gzip" || etag == "" {
		t.Fatalf("%d %v", rw.Code, rw.Header())
	}
	r.Header.Set("If-None-Match", etag)
	rw = httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != 304 {
		t.Fatal(rw.Code)
	}
	// Without gzip, as it is.
	var lib struct {
		ETag   string
		Tracks []struct {
			ID, P, C string
			SR, B, K int
		}
	}
	if err := json.NewDecoder(do(h, "GET", "/api/library", "", c, false).Body).Decode(&lib); err != nil ||
		lib.ETag != etag || len(lib.Tracks) != 3 {
		t.Fatalf("%v %+v", err, lib)
	}
	// each song's format, for an app away from Deck
	for _, tr := range lib.Tracks {
		if tr.C == "" || tr.SR == 0 {
			t.Errorf("no format: %+v", tr)
		}
		if strings.HasSuffix(tr.P, ".flac") && (tr.C != "FLAC" || tr.B == 0) {
			t.Errorf("flac: %+v", tr)
		}
	}
	var folders struct {
		Path string
		Dirs []struct {
			Name, Path string
			Art        *string
		}
		Tracks []string
	}
	json.NewDecoder(do(h, "GET", "/api/folders?path=Band", "", c, false).Body).Decode(&folders)
	if folders.Path != "Band" || len(folders.Dirs) != 1 || folders.Dirs[0].Path != "Band/Album" ||
		folders.Dirs[0].Art == nil || len(folders.Tracks) != 0 {
		t.Fatalf("%+v", folders)
	}
	for _, p := range []string{"..", "../etc", "Band/../..", "/etc/../.."} {
		if rw := do(h, "GET", "/api/folders?path="+p, "", c, false); rw.Code != 400 && rw.Code != 404 {
			t.Errorf("%s: %d", p, rw.Code)
		}
	}
	x := a.lib.Index()
	flac, _ := x.TrackAt("Band/Album/01 Song.flac")
	mp3, _ := x.TrackAt("Band/Album/02 Song.mp3")
	ogg, _ := x.TrackAt("Other/x.ogg")
	if rw := do(h, "GET", "/api/lyrics/"+flac.ID, "", c, false); rw.Body.String() != `{"synced":true,"lines":[{"ms":1000,"text":"Hello"}]}`+"\n" {
		t.Fatalf("lyrics: %s", rw.Body)
	}
	if rw := do(h, "GET", "/api/lyrics/"+ogg.ID, "", c, false); rw.Code != 200 || rw.Body.String() != `{"synced":false,"lines":[]}`+"\n" {
		t.Fatalf("no lyrics: %d", rw.Code)
	}

	// Pictures: the album's is its first song's own (the folder has none); a thumbnail, cached for good with v.
	al := x.AlbumOf(mp3)
	rw = do(h, "GET", "/api/art/album/"+al.ID+"?s=96&v=1", "", c, false)
	if rw.Code != 200 || rw.Header().Get("Content-Type") != "image/jpeg" ||
		rw.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("art: %d %v", rw.Code, rw.Header())
	}
	if cfg, f, err := image.DecodeConfig(rw.Body); err != nil || f != "jpeg" || cfg.Width > 96 {
		t.Fatalf("%+v %s %v", cfg, f, err)
	}
	if rw := do(h, "GET", "/api/art/album/"+al.ID, "", c, false); rw.Code != 200 || rw.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("original: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/art/album/"+al.ID+"?s=100", "", c, false); rw.Code != 400 {
		t.Fatalf("size: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/art/track/"+ogg.ID, "", c, false); rw.Code != 200 { // its album's
		t.Fatalf("track: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/art/folder?path=Other", "", c, false); rw.Code != 404 {
		t.Fatalf("none: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/art/folder?path=Band%2FAlbum&s=192", "", c, false); rw.Code != 200 {
		t.Fatalf("folder: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/playlists", "", c, false); rw.Body.String() != `{"playlists":[]}`+"\n" {
		t.Fatalf("%s", rw.Body)
	}
	if rw := do(h, "GET", "/api/nothing", "", c, false); rw.Code != 404 {
		t.Fatal(rw.Code)
	}
}

func TestCommands(t *testing.T) {
	a, h := testApp(t, true)
	c := signedIn(a)
	x := a.lib.Index()
	ogg, _ := x.TrackAt("Other/x.ogg")
	flac, _ := x.TrackAt("Band/Album/01 Song.flac")
	for end := time.Now().Add(3 * time.Second); !a.bridge.Snapshot().Present; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the simulator wrote no state")
		}
	}
	cmd := func(body string) map[string]any {
		t.Helper()
		rw := do(h, "POST", "/api/cmd", body, c, true)
		var out map[string]any
		json.NewDecoder(rw.Body).Decode(&out)
		return out
	}
	if out := cmd(`{"op":"play","tracks":["nope","` + ogg.ID + `","` + flac.ID + `"],"start":2}`); out["ok"] != true {
		t.Fatalf("%v", out)
	}
	snap := a.bridge.Snapshot()
	if snap.Status != "playing" || snap.Path != "/mnt/mmc/Band/Album/01 Song.flac" || snap.Count != 2 {
		t.Fatalf("%+v", snap)
	}
	if out := cmd(`{"op":"jump","index":5}`); out["ok"] != false || out["error"] != "No such song in the queue" {
		t.Fatalf("%v", out)
	}
	if rw := do(h, "POST", "/api/cmd", `{"op":"volume","level":101}`, c, true); rw.Code != 400 {
		t.Fatal(rw.Code)
	}
	if out := cmd(`{"op":"volume","level":12}`); out["ok"] != true || out["v"] == nil {
		t.Fatalf("%v", out)
	}
	if a.bridge.Snapshot().Volume != 12 {
		t.Fatal("volume")
	}
	var q struct {
		Hash  string
		Pos   int
		Items []struct {
			I     int
			ID    *string
			Title string
		}
	}
	json.NewDecoder(do(h, "GET", "/api/queue", "", c, false).Body).Decode(&q)
	if q.Pos != 1 || len(q.Items) != 2 || *q.Items[1].ID != flac.ID || q.Items[1].Title != "Song" {
		t.Fatalf("%+v", q)
	}
	a.mu.Lock()
	held := !a.cmdAt.IsZero()
	a.mu.Unlock()
	if !held {
		t.Fatal("a command didn't hold standby off")
	}
}

// event is one Server-Sent Event.
type event struct {
	kind, id string
	data     map[string]json.RawMessage
}

func readEvent(t *testing.T, r *bufio.Reader) event {
	t.Helper()
	var e event
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "" && e.kind != "":
			return e
		case strings.HasPrefix(line, "event: "):
			e.kind = line[7:]
		case strings.HasPrefix(line, "id: "):
			e.id = line[4:]
		case strings.HasPrefix(line, "data: "):
			json.Unmarshal([]byte(line[6:]), &e.data)
		}
	}
}

func openEvents(t *testing.T, srv *httptest.Server, a *app, last string) (*bufio.Reader, func()) {
	req, _ := http.NewRequest("GET", srv.URL+"/api/events", nil)
	req.AddCookie(signedIn(a))
	if last != "" {
		req.Header.Set("Last-Event-ID", last)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%v %v", err, resp)
	}
	return bufio.NewReader(resp.Body), func() { resp.Body.Close() }
}

func TestEvents(t *testing.T) {
	a, h := testApp(t, true)
	srv := httptest.NewServer(h)
	defer srv.Close()
	for end := time.Now().Add(3 * time.Second); !a.bridge.Snapshot().Present; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the simulator wrote no state")
		}
	}
	r, closeIt := openEvents(t, srv, a, "")
	e := readEvent(t, r)
	if e.kind != "state" || string(e.data["connected"]) != "true" || e.data["playback"] == nil || e.data["queue"] == nil {
		t.Fatalf("%+v", e)
	}
	if lib := readEvent(t, r); lib.kind != "library" || string(lib.data["state"]) != `"ready"` {
		t.Fatalf("%+v", lib)
	}
	a.mu.Lock()
	streams := a.streams
	a.mu.Unlock()
	if streams != 1 {
		t.Fatal("stream not counted")
	}
	first := e.id
	do(h, "POST", "/api/cmd", `{"op":"volume","level":33}`, signedIn(a), true)
	p := readEvent(t, r)
	if p.kind != "patch" || string(p.data["volume"]) != `{"level":33,"max":100}` || p.data["track"] != nil {
		t.Fatalf("%+v", p)
	}
	closeIt()

	// Back with the first id: one patch of what changed since.
	do(h, "POST", "/api/cmd", `{"op":"repeat","mode":4}`, signedIn(a), true)
	r, closeIt = openEvents(t, srv, a, first)
	defer closeIt()
	e = readEvent(t, r)
	if e.kind != "patch" || e.data["volume"] == nil || e.data["modes"] == nil || e.data["track"] != nil {
		t.Fatalf("%+v", e)
	}
	// An id from another run: the whole state.
	r2, close2 := openEvents(t, srv, a, "17")
	defer close2()
	if e := readEvent(t, r2); e.kind != "state" {
		t.Fatalf("%+v", e)
	}
}

// The accent: null without one (older firmware), then a patch as the Q2's changes.
func TestAccentEvents(t *testing.T) {
	a, h := testApp(t, false)
	f := player.FilesIn(a.opts.tmp, id)
	os.WriteFile(f.Caps, []byte("player\n"), 0o644)
	q2.WriteFile(f.State, []byte("status=paused\nsec=0\n"))
	srv := httptest.NewServer(h)
	defer srv.Close()
	wait := func(want string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); a.bridge.Snapshot().Accent != want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("accent %q", a.bridge.Snapshot().Accent)
			}
		}
	}
	wait("")
	for end := time.Now().Add(3 * time.Second); !a.bridge.Snapshot().Present; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no state")
		}
	}
	r, closeIt := openEvents(t, srv, a, "")
	defer closeIt()
	if e := readEvent(t, r); e.kind != "state" || string(e.data["accent"]) != "null" {
		t.Fatalf("%+v", e)
	}
	readEvent(t, r) // the library's
	q2.WriteFile(f.State, []byte("status=paused\nsec=0\naccent=447CDD\n"))
	if e := readEvent(t, r); e.kind != "patch" || string(e.data["accent"]) != `"#447cdd"` || e.data["playback"] != nil {
		t.Fatalf("%+v", e)
	}
	q2.WriteFile(f.State, []byte("status=paused\nsec=0\naccent=nonsense\n"))
	if e := readEvent(t, r); string(e.data["accent"]) != "null" {
		t.Fatalf("%+v", e)
	}
}

func TestDevice(t *testing.T) {
	a, _ := testApp(t, false)
	a.addr = "10.0.0.2:8030"
	rep := a.device(q2spot.Request{ID: "1", Op: "menu"})
	if len(rep.Rows) != 3 || rep.Rows[0].Kind != "remote" || rep.Rows[1].Subtitle != "3 songs · 1 album" ||
		rep.Rows[2].Title != "No player control" || rep.Message != "refresh" {
		t.Fatalf("%+v", rep)
	}
	if count(1987, "song") != "1,987 songs" || count(1, "album") != "1 album" || count(1234567, "x") != "1,234,567 xs" {
		t.Fatal("count")
	}
}

// The screen: a key frame first, rectangles as the simulator's screen changes under the input
// commands, and refusals of bad input.
func TestScreen(t *testing.T) {
	a, h := testApp(t, true)
	for end := time.Now().Add(3 * time.Second); !a.bridge.Has("input"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no caps")
		}
	}
	c := signedIn(a)
	if rw := do(h, "GET", "/api/info", "", c, false); !strings.Contains(rw.Body.String(), `"screen":true`) {
		t.Fatalf("%s", rw.Body)
	}
	if rw := do(h, "GET", "/api/screen?fps=31", "", c, false); rw.Code != 400 {
		t.Fatal(rw.Code)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/screen?fps=30", nil)
	req.AddCookie(c)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/octet-stream" {
		t.Fatal(err, resp)
	}
	defer resp.Body.Close()
	next := func() (kind byte, x, y, w, hh int) {
		t.Helper()
		var hd [screen.HeaderSize]byte
		if _, err := io.ReadFull(resp.Body, hd[:]); err != nil || string(hd[:4]) != "Q2SC" {
			t.Fatal(err, hd)
		}
		n := int(binary.LittleEndian.Uint32(hd[16:]))
		io.CopyN(io.Discard, resp.Body, int64(n))
		u := func(i int) int { return int(binary.LittleEndian.Uint16(hd[i:])) }
		return hd[4], u(8), u(10), u(12), u(14)
	}
	if k, x, y, w, hh := next(); k != screen.KindKey || x != 0 || y != 0 || w != 375 || hh != 320 {
		t.Fatal(k, x, y, w, hh)
	}
	cmd := func(body string) string {
		return do(h, "POST", "/api/cmd", body, c, true).Body.String()
	}
	if out := cmd(`{"op":"wheel","ticks":2}`); !strings.Contains(out, `"ok":true`) {
		t.Fatal(out)
	}
	if k, _, y, _, _ := next(); k != screen.KindRect || y > 26+32 { // the selection bar moved down two rows
		t.Fatal(k, y)
	}
	for body, want := range map[string]string{
		`{"op":"key","name":"menu"}`:                   "name is",
		`{"op":"key","name":"centre","action":"hold"}`: "action is",
		`{"op":"wheel","ticks":0}`:                     "ticks is",
		`{"op":"touch","phase":"d","x":375,"y":0}`:     "x is",
		`{"op":"touch","phase":"q","x":1,"y":1}`:       "phase is",
		`{"op":"touch","phase":"d","x":1}`:             "y is",
	} {
		if rw := do(h, "POST", "/api/cmd", body, c, true); rw.Code != 400 || !strings.Contains(rw.Body.String(), want) {
			t.Errorf("%s: %d %s", body, rw.Code, rw.Body)
		}
	}
	for _, body := range []string{`{"op":"key","name":"centre","action":"down"}`, `{"op":"key","name":"centre","action":"up"}`,
		`{"op":"touch","phase":"d","x":10,"y":300}`, `{"op":"touch","phase":"u","x":10,"y":300}`, `{"op":"wake"}`} {
		if out := cmd(body); !strings.Contains(out, `"ok":true`) {
			t.Errorf("%s: %s", body, out)
		}
	}
}

// Without the caps word input, no screen and no input.
func TestNoInput(t *testing.T) {
	a, h := testApp(t, false)
	os.WriteFile(player.FilesIn(a.opts.tmp, id).Caps, []byte("player\n"), 0o644)
	c := signedIn(a)
	if rw := do(h, "GET", "/api/info", "", c, false); !strings.Contains(rw.Body.String(), `"screen":false`) {
		t.Fatalf("%s", rw.Body)
	}
	if rw := do(h, "GET", "/api/screen", "", c, false); rw.Code != 503 {
		t.Fatal(rw.Code)
	}
	if rw := do(h, "POST", "/api/cmd", `{"op":"wake"}`, c, true); !strings.Contains(rw.Body.String(), "drive its screen") {
		t.Fatalf("%s", rw.Body)
	}
}

// EQ Studio's editor, under /eq/ only while EQ Studio is installed, behind Deck's sign-in, and live
// on the simulator; without the caps word eq, an editor that saves to the card.
func TestEQ(t *testing.T) {
	a, h := testApp(t, true)
	c := signedIn(a)
	eqs := filepath.Join(a.opts.card, ".eq-studio")
	for _, u := range []string{"/eq/", "/eq/api/state", "/eq/presets.json"} {
		if rw := do(h, "GET", u, "", c, false); rw.Code != 404 {
			t.Fatalf("%s without EQ Studio: %d", u, rw.Code)
		}
	}
	if rw := do(h, "GET", "/api/eq", "", c, false); rw.Body.String() != `{"installed":false}`+"\n" {
		t.Fatalf("without EQ Studio: %s", rw.Body)
	}
	os.MkdirAll(eqs, 0o755)
	os.WriteFile(filepath.Join(eqs, "q2-eq-studio"), nil, 0o755)
	if rw := do(h, "GET", "/api/eq", "", c, false); rw.Body.String() != `{"installed":true}`+"\n" {
		t.Fatalf("with EQ Studio: %s", rw.Body)
	}
	os.WriteFile(filepath.Join(eqs, "presets.json.gz"), []byte("catalogue"), 0o644)
	rw := do(h, "GET", "/eq/", "", nil, false)
	hd := rw.Header()
	if rw.Code != 200 || !strings.Contains(rw.Body.String(), "<title>EQ Studio</title>") || hd.Get("X-Frame-Options") != "SAMEORIGIN" ||
		!strings.Contains(hd.Get("Content-Security-Policy"), "https://squig.link") || !strings.HasSuffix(hd.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatalf("page: %d %v", rw.Code, hd)
	}
	if rw := do(h, "GET", "/", "", nil, false); !strings.Contains(rw.Header().Get("Content-Security-Policy"), "frame-src 'self'") {
		t.Fatalf("Deck's page can't frame it: %v", rw.Header())
	}
	if rw := do(h, "GET", "/eq/presets.json", "", nil, false); rw.Code != 200 || rw.Body.String() != "catalogue" {
		t.Fatalf("presets: %d %s", rw.Code, rw.Body)
	}
	if rw := do(h, "GET", "/eq/api/state", "", nil, false); rw.Code != 401 {
		t.Fatalf("no cookie: %d", rw.Code)
	}
	if rw := do(h, "POST", "/eq/api/login", `{"pin":"`+a.set.PIN+`"}`, nil, true); rw.Code != 200 || cookie(rw) == nil {
		t.Fatalf("Deck's PIN: %d", rw.Code)
	}
	for _, s := range []struct{ method, url, body, want string }{
		{"GET", "/eq/api/state", "", `"live":true,"mode":"peq"`},
		{"PUT", "/eq/api/eq", "Filter 1: ON PK Fc 1000 Hz Gain -3 dB Q 1.41\n", `{"mode":"peq","ok":true}`},
		{"PUT", "/eq/api/mode", `{"on":false}`, `{"mode":"off","ok":true}`},
		{"GET", "/eq/api/state", "", `"mode":"off","preset":"Filter 1: ON PK Fc 1000 Hz Gain -3 dB Q 1.41\n","tone":{"q2":true,"up":false}}`},
		{"PUT", "/eq/api/card/file?name=Mine.txt", "Filter 1: ON PK Fc 100 Hz Gain 2 dB Q 1\n", `{"ok":true}`},
		{"GET", "/eq/api/card", "", `"file":"Mine.txt"`},
	} {
		if rw := do(h, s.method, s.url, s.body, c, true); rw.Code != 200 || !strings.Contains(rw.Body.String(), s.want) {
			t.Errorf("%s %s: %d %s", s.method, s.url, rw.Code, rw.Body)
		}
	}
	if a.cmdAt.IsZero() {
		t.Error("an EQ set didn't hold standby off")
	}
	if b, _ := os.ReadFile(filepath.Join(a.opts.card, "EQ", "Mine.txt")); !strings.HasPrefix(string(b), "Filter 1:") {
		t.Errorf("the card's EQ folder: %q", b)
	}
	os.WriteFile(a.eq.Caps, []byte("player input\n"), 0o644) // a Q2 Pod without the live EQ
	if rw := do(h, "GET", "/eq/api/state", "", c, false); !strings.Contains(rw.Body.String(), `"live":false`) {
		t.Errorf("not live: %s", rw.Body)
	}
	if rw := do(h, "PUT", "/eq/api/mode", `{"on":true}`, c, true); rw.Code != 503 {
		t.Errorf("not live: %d", rw.Code)
	}
	moved := filepath.Join(a.opts.card, ".q2", "apps", "eq-studio")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	os.WriteFile(filepath.Join(eqs, "q2app"), []byte("relocatable=1\n"), 0o644)
	if err := os.Rename(eqs, moved); err != nil {
		t.Fatal(err)
	}
	if rw := do(h, "GET", "/eq/presets.json", "", nil, false); rw.Code != 200 || rw.Body.String() != "catalogue" {
		t.Fatalf("moved presets: %d %s", rw.Code, rw.Body)
	}
	os.Remove(filepath.Join(moved, "q2-eq-studio"))
	if rw := do(h, "GET", "/eq/", "", nil, false); rw.Code != 404 {
		t.Fatalf("EQ Studio gone: %d", rw.Code)
	}
}

func TestPersistKeepsConfigWhole(t *testing.T) {
	a, _ := testApp(t, false)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a.mu.Lock()
			a.set.Tailnet = "http://" + strings.Repeat("x", (i*37)%400) + ":8030"
			a.mu.Unlock()
			if err := a.persist(); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	b, _ := os.ReadFile(filepath.Join(a.opts.dir, "config.json"))
	var got settings
	if err := json.Unmarshal(b, &got); err != nil || got != a.set {
		t.Fatalf("config.json %v, want %+v: %q", err, a.set, b)
	}
}

func TestSetWiFiAtOnce(t *testing.T) {
	a, _ := testApp(t, false)
	q2app := filepath.Join(a.opts.dir, "q2app")
	for round := 0; round < 40; round++ {
		os.WriteFile(q2app, []byte("name=Deck\n\nplayer=1\n"), 0o644)
		var wg sync.WaitGroup
		for i := 0; i < 40; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if err := a.setWiFi(i%2 == 0); err != nil {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		want := "name=Deck\n\nplayer=1\n"
		if a.set.WiFi {
			want += "wifi=1\n"
		}
		if b, _ := os.ReadFile(q2app); string(b) != want {
			t.Fatalf("q2app %q, want %q", b, want)
		}
	}
}
