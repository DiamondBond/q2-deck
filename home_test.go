// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/mdns"
	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
	"github.com/DiamondBond/q2-deck/internal/qr"
)

// quietGroup is a network where nobody else answers: the responder probes, takes the name and hears
// nothing.
type quietGroup struct {
	closed chan struct{}
	once   sync.Once
}

func (g *quietGroup) ReadFromUDP([]byte) (int, *net.UDPAddr, error) {
	<-g.closed
	return 0, nil, net.ErrClosed
}
func (g *quietGroup) WriteToUDP(b []byte, _ *net.UDPAddr) (int, error) { return len(b), nil }
func (g *quietGroup) Close() error                                     { g.once.Do(func() { close(g.closed) }); return nil }

func homeOf(t *testing.T, body string) homeJSON {
	t.Helper()
	var h homeJSON
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return h
}

func TestHello(t *testing.T) {
	a, h := testApp(t, false)
	rw := do(h, "GET", "/api/hello", "", nil, false)
	if rw.Code != 200 || rw.Header().Get("Access-Control-Allow-Origin") != "*" ||
		rw.Body.String() != `{"app":"deck","boot":"`+a.boot+`","id":"`+a.set.ID+`"}`+"\n" || len(a.boot) != 12 || len(a.set.ID) != 12 || a.set.ID == a.set.Key {
		t.Fatalf("%d %v %s", rw.Code, rw.Header(), rw.Body)
	}
	if strings.Contains(rw.Body.String(), a.set.Key) {
		t.Fatal("the key, unasked")
	}
}

func TestHome(t *testing.T) {
	a, h := testApp(t, false)
	if rw := do(h, "GET", "/api/home", "", nil, false); rw.Code != 401 {
		t.Fatalf("signed out: %d", rw.Code)
	}
	c := signedIn(a)
	got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String())
	if got.Local != nil || got.URL != nil || got.Boot != a.boot || got.StartWithWiFi || got.FollowsWiFi {
		t.Fatalf("before the name: %+v", got)
	}

	// The name answered: its address, and the one that signs in there.
	g := &quietGroup{closed: make(chan struct{})}
	a.port = 8030
	a.mdns.Addr = func() net.IP { return net.IPv4(192, 168, 1, 50) }
	a.mdns.Listen = func(net.IP) (mdns.PacketConn, error) { return g, nil }
	a.goRun(a.mdns.Run)
	for end := time.Now().Add(3 * time.Second); a.mdns.Name() == ""; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no name")
		}
	}
	got = homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String())
	if got.Local == nil || *got.Local != "q2deck.local:8030" || got.URL == nil || *got.URL != "http://q2deck.local:8030/?k="+a.set.Key {
		t.Fatalf("with the name: %+v", got)
	}
	if p := do(h, "GET", "/", "", nil, false).Header().Get("Content-Security-Policy"); !strings.Contains(p, "connect-src 'self' http://*:8030 https://*:8030;") {
		t.Fatal(p)
	}
}

func TestStartWithWiFi(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	q2app := filepath.Join(a.opts.dir, "q2app")
	os.WriteFile(q2app, []byte("name=Deck\r\nqr=1\nrow=library\nplayer=1\n"), 0o644)
	caps := player.FilesIn(a.opts.tmp, id).Caps
	os.WriteFile(caps, []byte("player switch\n"), 0o644)

	// Firmware without the word: no row on the Q2, and Deck still stops when idle.
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; len(rows) != 2 || rows[1].Title != "Library" {
		t.Fatalf("rows without wifi: %+v", rows)
	}
	os.WriteFile(caps, []byte("player switch wifi\n"), 0o644)
	rows := a.device(q2spot.Request{Op: "menu"}).Rows
	if rows[1] != (q2spot.Row{Kind: "switch", URI: "wifi", Title: "Start with Wi-Fi", Subtitle: "off"}) {
		t.Fatalf("switch: %+v", rows[1])
	}

	if rw := do(h, "POST", "/api/home", `{"startWithWifi":true}`, c, false); rw.Code != 400 {
		t.Fatalf("no X-Q2: %d", rw.Code)
	}
	if rw := do(h, "POST", "/api/home", `{}`, c, true); rw.Code != 400 {
		t.Fatalf("no field: %d", rw.Code)
	}
	rw := do(h, "POST", "/api/home", `{"startWithWifi":true}`, c, true)
	if got := homeOf(t, rw.Body.String()); rw.Code != 200 || !strings.Contains(rw.Body.String(), `"ok":true`) || !got.StartWithWiFi || !got.FollowsWiFi {
		t.Fatalf("on: %d %s", rw.Code, rw.Body)
	}
	if b, _ := os.ReadFile(q2app); string(b) != "name=Deck\nqr=1\nrow=library\nplayer=1\nwifi=1\n" {
		t.Fatalf("q2app: %q", b)
	}
	if s := loadSettings(a.opts.dir, "x"); !s.WiFi {
		t.Fatal("not kept in config.json")
	}
	if !a.followsWiFi() {
		t.Fatal("following Wi-Fi, it would still stop when idle")
	}
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; rows[1].Subtitle != "on" {
		t.Fatalf("the Q2's switch: %+v", rows[1])
	}

	// An App Store update brings the shipped q2app back; the next start puts the line back.
	os.WriteFile(q2app, []byte("name=Deck\nqr=1\nrow=library\nplayer=1\n"), 0o644)
	a.keepWiFi()
	if !q2appWiFi(a.opts.dir) {
		t.Fatal("not put back")
	}

	// Off from the Q2's own switch: the line goes, the rest stays.
	if r := a.device(q2spot.Request{Op: "wifi"}); r.Status != "" || !strings.Contains(r.Message, "stops when unused") {
		t.Fatalf("off: %+v", r)
	}
	if b, _ := os.ReadFile(q2app); string(b) != "name=Deck\nqr=1\nrow=library\nplayer=1\n" {
		t.Fatalf("q2app: %q", b)
	}
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.StartWithWiFi || !got.FollowsWiFi {
		t.Fatalf("%+v", got)
	}

	// Without the word switch: an action row saying On or Off.
	os.WriteFile(caps, []byte("player wifi\n"), 0o644)
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; rows[1] != (q2spot.Row{Kind: "action", URI: "wifi", Title: "Start with Wi-Fi", Subtitle: "Off"}) {
		t.Fatalf("action: %+v", rows[1])
	}
}

func TestKeepWiFi(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	caps := player.FilesIn(a.opts.tmp, id).Caps
	wifiHold := func() string {
		b, _ := os.ReadFile(a.status.Path)
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, "wifi_hold="); ok {
				return v
			}
		}
		return ""
	}

	// Firmware that holds Wi-Fi, Start with Wi-Fi off: no row, as Deck's run holds the radio anyway.
	os.WriteFile(caps, []byte("player switch wifi wifihold\n"), 0o644)
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; len(rows) != 3 || rows[2].Title != "Library" {
		t.Fatalf("rows with Start with Wi-Fi off: %+v", rows)
	}
	a.setWiFi(true)
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; rows[2] != (q2spot.Row{Kind: "switch", URI: "wifihold", Title: "Keep Wi-Fi On", Subtitle: "off"}) {
		t.Fatalf("switch: %+v", rows)
	}
	a.writeState()
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.KeepWiFi || !got.HoldsWiFi || wifiHold() != "0" {
		t.Fatalf("off by default: %+v %q", got, wifiHold())
	}

	// On from the Q2's switch: kept in config.json, asked for in the status file at once.
	if r := a.device(q2spot.Request{Op: "wifihold"}); r.Status != "" || !strings.Contains(r.Message, "leaves Wi-Fi on") {
		t.Fatalf("on: %+v", r)
	}
	if s := loadSettings(a.opts.dir, "x"); !s.KeepWiFi || wifiHold() != "1" {
		t.Fatalf("kept %v, asked %q", s.KeepWiFi, wifiHold())
	}

	// Start with Wi-Fi off: Deck no longer asks, as one started from Apps already holds the radio.
	a.setWiFi(false)
	if a.writeState(); wifiHold() != "0" {
		t.Fatal("asked without Start with Wi-Fi")
	}
	a.setWiFi(true)

	// The firmware reads the status file's first 1,534 bytes: the ask is inside them with the
	// longest code, a tailnet's HTTPS name.
	if q2.LocalIP() != "" {
		a.mu.Lock()
		a.set.Prefer, a.set.Tailnet = "tailnet", "https://"+strings.Repeat("q", 63)+"."+strings.Repeat("t", 40)+".ts.net:8030"
		a.mu.Unlock()
		a.writeState()
		b, _ := os.ReadFile(a.status.Path)
		if i := strings.Index(string(b), "wifi_hold=1\n"); i < 0 || i+len("wifi_hold=1\n") > 1534 {
			t.Fatalf("wifi_hold at %d of %d bytes", i, len(b))
		}
	}

	// Off from Settings.
	rw := do(h, "POST", "/api/home", `{"keepWifi":false}`, c, true)
	if got := homeOf(t, rw.Body.String()); rw.Code != 200 || got.KeepWiFi || wifiHold() != "0" {
		t.Fatalf("off: %d %s", rw.Code, rw.Body)
	}

	// Firmware without the word: no row.
	os.WriteFile(caps, []byte("player switch wifi\n"), 0o644)
	if rows := a.device(q2spot.Request{Op: "menu"}).Rows; rows[2].Title != "Library" {
		t.Fatalf("rows without wifihold: %+v", rows)
	}
}

func TestManifest(t *testing.T) {
	a, h := testApp(t, false)
	read := func(signedIn bool) map[string]any {
		t.Helper()
		var c = signedInOrNil(a, signedIn)
		rw := do(h, "GET", "/manifest.webmanifest", "", c, false)
		var m map[string]any
		if rw.Code != 200 || rw.Header().Get("Content-Type") != "application/manifest+json" ||
			rw.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rw.Body.Bytes(), &m) != nil {
			t.Fatalf("%d %v %s", rw.Code, rw.Header(), rw.Body)
		}
		return m
	}
	if m := read(false); m["start_url"] != "/" || m["id"] != "/" || m["display"] != "standalone" || m["name"] != "Deck" {
		t.Fatalf("signed out: %v", m)
	}
	if m := read(true); m["start_url"] != "/?k="+a.set.Key || m["id"] != "/" {
		t.Fatalf("signed in: %v", m)
	}
}

func signedInOrNil(a *app, yes bool) *http.Cookie {
	if !yes {
		return nil
	}
	return signedIn(a)
}

func TestDefaultHost(t *testing.T) {
	for o, want := range map[options]string{{}: "q2deck", {sim: true}: "q2deck-sim", {host: "Den"}: "den",
		{host: "off"}: "q2deck", {host: "no_good"}: "q2deck"} {
		if got := defaultHost(o); got != want {
			t.Errorf("%+v: %q, want %q", o, got, want)
		}
	}
	a := &app{opts: options{host: "off"}}
	if a.newResponder() != nil {
		t.Fatal("-host off answers")
	}
	a = &app{opts: options{host: "Den"}, set: settings{Host: "q2deck"}}
	if r := a.newResponder(); r.Host != "den" {
		t.Fatal(r.Host)
	}
	a = &app{set: settings{Host: "q2deck-2"}}
	if r := a.newResponder(); r.Host != "q2deck-2" {
		t.Fatal(r.Host)
	}
}

func TestHomeQR(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	if rw := do(h, "GET", "/api/home/qr", "", nil, false); rw.Code != 401 {
		t.Fatalf("signed out: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/home/qr", "", c, false); rw.Code != 404 {
		t.Fatalf("no Wi-Fi, no name: %d", rw.Code)
	}
	svg := func(url string) string {
		code, err := qr.Encode([]byte(url))
		if err != nil {
			t.Fatal(err)
		}
		return string(qrSVG(code))
	}
	a.mu.Lock()
	a.addr = "192.168.1.50:8030"
	a.mu.Unlock()
	rw := do(h, "GET", "/api/home/qr", "", c, false)
	if rw.Code != 200 || rw.Header().Get("Content-Type") != "image/svg+xml" || rw.Header().Get("Cache-Control") != "no-store" ||
		rw.Body.String() != svg("http://192.168.1.50:8030/?k="+a.set.Key) {
		t.Fatalf("Wi-Fi: %d %v", rw.Code, rw.Header())
	}
	if !strings.HasPrefix(rw.Body.String(), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `) || !strings.Contains(rw.Body.String(), "M4 4h1v1h-1z") {
		t.Fatalf("not a code with its quiet zone: %.120s", rw.Body)
	}
	r := httptest.NewRequest("GET", "/api/home/qr?here=https", nil)
	r.Host = "q2-pod.tail1234.ts.net:8030"
	r.AddCookie(c)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Body.String() != svg("https://q2-pod.tail1234.ts.net:8030/?k="+a.set.Key) {
		t.Fatal("a tailnet's address")
	}
}

// The hotspot button, made once on the phone, is kept on the Q2 for a page at any address.
func TestHotspotButton(t *testing.T) {
	a, h := testApp(t, true)
	c := signedIn(a)
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.HotspotButton {
		t.Fatalf("off at first: %+v", got)
	}
	rw := do(h, "POST", "/api/home", `{"hotspotButton":true}`, c, true)
	if got := homeOf(t, rw.Body.String()); rw.Code != 200 || !got.HotspotButton {
		t.Fatalf("on: %d %s", rw.Code, rw.Body)
	}
	if s := loadSettings(a.opts.dir, "q2deck"); !s.Hotspot {
		t.Fatalf("kept on the card: %+v", s)
	}
	if rw := do(h, "POST", "/api/home", `{"hotspotButton":"yes"}`, c, true); rw.Code != 400 {
		t.Fatalf("not a bool: %d", rw.Code)
	}
	if rw := do(h, "POST", "/api/home", `{"hotspotButton":false}`, nil, true); rw.Code == 200 {
		t.Fatalf("signed out: %d", rw.Code)
	}
	do(h, "POST", "/api/home", `{"hotspotButton":false}`, c, true)
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.HotspotButton {
		t.Fatalf("off again: %+v", got)
	}
}
