// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
	"github.com/DiamondBond/q2-deck/internal/qr"
)

func TestTailnetOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Q2-Pod.tail1234.ts.net:8030":   "https://q2-pod.tail1234.ts.net:8030",
		"https://q2-pod.tail1234.ts.net:8030/":  "https://q2-pod.tail1234.ts.net:8030",
		"http://100.101.102.103:8030":           "http://100.101.102.103:8030",
		"http://100.101.102.103:8031":           "", // not Deck's port
		"http://192.168.1.50:8030":              "", // the Wi-Fi's
		"http://q2deck.local:8030":              "",
		"https://evil.example:8030":             "",
		"https://ts.net:8030":                   "",
		"https://x.ts.net:8030/?k=1":            "",
		"ftp://100.101.102.103:8030":            "",
		"https://u@q2-pod.tail1234.ts.net:8030": "",
		"http://100.128.0.1:8030":               "",                   // past 100.64/10
		"http://Q2-Pod:8030":                    "http://q2-pod:8030", // a short name: MagicDNS's
		"http://localhost:8030":                 "",
		"http://q2_pod:8030":                    "",
	} {
		if got := tailnetOrigin(in, 8030); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// tailscaleCard puts the Tailscale app's files where Deck looks: its q2app and settings on the card,
// its lines in a resolv.conf.
func tailscaleCard(t *testing.T, card, settings string, search bool) {
	t.Helper()
	os.MkdirAll(filepath.Join(card, ".tailscale"), 0o755)
	os.WriteFile(filepath.Join(card, ".tailscale", "q2app"), []byte("name=Tailscale\nwifi=1\n"), 0o644)
	os.WriteFile(filepath.Join(card, ".tailscale", "settings"), []byte(settings), 0o644)
	conf := "nameserver 192.168.1.1 # wlan0\n"
	if search {
		conf = "nameserver 127.0.0.1 # q2-tailscale\nsearch tail1234.ts.net # q2-tailscale\n" + conf
	}
	resolvConf = filepath.Join(t.TempDir(), "resolv.conf")
	os.WriteFile(resolvConf, []byte(conf), 0o644)
	t.Cleanup(func() { resolvConf = "/etc/resolv.conf" })
}

func TestTailnetGuess(t *testing.T) {
	card := t.TempDir()
	if g := tailnetGuess(card, 8030); g != nil {
		t.Fatalf("no Tailscale app: %q", g)
	}
	was := lookupTailnet
	t.Cleanup(func() { lookupTailnet = was })
	lookupTailnet = func(name string) (string, error) {
		if name == "den.tail1234.ts.net" {
			return "100.101.102.103", nil
		}
		return "", errors.New("no such name")
	}
	for _, c := range []struct {
		settings string
		search   bool
		want     string
	}{
		// HTTPS chosen: its name over HTTPS first; then its short names (MagicDNS, never upgraded to
		// HTTPS), its IP where the Q2 can look itself up, and its full name over plain HTTP
		{"hostname=q2-pod\nports=\napps=on\nhttps=on\n", true, "https://q2-pod.tail1234.ts.net:8030 http://q2-pod:8030 http://q2-pod-1:8030 http://q2-pod-2:8030 http://q2-pod.tail1234.ts.net:8030"},
		{"hostname=Den\napps=on\n", true, "http://den:8030 http://den-1:8030 http://den-2:8030 http://100.101.102.103:8030 http://den.tail1234.ts.net:8030"},
		{"hostname=q2-pod\nhttps=on\n", true, ""}, // not sharing apps' pages
		// not connected (no search line): its short names only, which a phone's Tailscale resolves
		{"hostname=q2-pod\napps=on\nhttps=on\n", false, "http://q2-pod:8030 http://q2-pod-1:8030 http://q2-pod-2:8030"},
	} {
		tailscaleCard(t, card, c.settings, c.search)
		if g := strings.Join(tailnetGuess(card, 8030), " "); g != c.want {
			t.Errorf("%q, search %v: %q, want %q", c.settings, c.search, g, c.want)
		}
	}
}

func TestPreferTailnet(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	a.port = 8030
	home := func() homeJSON { return homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()) }
	if got := home(); got.Tailscale != "none" || got.Tailnet != nil || got.Prefer != "wifi" {
		t.Fatalf("no Tailscale: %+v", got)
	}

	tailscaleCard(t, a.opts.card, "hostname=q2-pod\napps=on\nhttps=on\n", true)
	a.guess = guesses{} // looked at again now, not in half a minute
	got := home()
	if got.Tailscale != "sharing" || got.Tailnet == nil || *got.Tailnet != "https://q2-pod.tail1234.ts.net:8030" || got.TailnetConfirmed ||
		*got.TailnetURL != "https://q2-pod.tail1234.ts.net:8030/?k="+a.set.Key {
		t.Fatalf("guessed: %+v", got)
	}

	// Preferred before a page has reached Deck there: kept, the Q2's code still the Wi-Fi's.
	if rw := do(h, "POST", "/api/home", `{"prefer":"tailnet"}`, c, true); rw.Code != 200 || homeOf(t, rw.Body.String()).Prefer != "tailnet" {
		t.Fatalf("prefer before reached: %d %s", rw.Code, rw.Body)
	}
	if ip := q2.LocalIP(); ip != "" {
		if state, _ := os.ReadFile(a.status.Path); !strings.Contains(string(state), "addr="+ip+":8030\n") {
			t.Fatalf("not reached, the code went to the tailnet: %s", state)
		}
	}
	if rw := do(h, "POST", "/api/home", `{"tailnet":"https://evil.example:8030"}`, c, true); rw.Code != 400 {
		t.Fatalf("not a tailnet's: %d", rw.Code)
	}
	if rw := do(h, "POST", "/api/home", `{"prefer":"anywhere"}`, c, true); rw.Code != 400 {
		t.Fatalf("bad prefer: %d", rw.Code)
	}
	rw := do(h, "POST", "/api/home", `{"tailnet":"https://Q2-Pod.tail1234.ts.net:8030","prefer":"tailnet"}`, c, true)
	if got = homeOf(t, rw.Body.String()); rw.Code != 200 || !got.TailnetConfirmed || got.Prefer != "tailnet" {
		t.Fatalf("reached and preferred: %d %s", rw.Code, rw.Body)
	}
	if s := loadSettings(a.opts.dir, "x"); s.Tailnet != "https://q2-pod.tail1234.ts.net:8030" || s.Prefer != "tailnet" {
		t.Fatalf("config.json: %+v", s)
	}

	// The Q2's code and row: the tailnet's address.
	if q2.LocalIP() != "" {
		state, _ := os.ReadFile(a.status.Path)
		code, _ := qr.Encode([]byte("https://q2-pod.tail1234.ts.net:8030/?k=" + a.set.Key))
		if !strings.Contains(string(state), "addr=q2-pod.tail1234.ts.net:8030\n") || !strings.Contains(string(state), "qr="+code.Hex()+"\n") ||
			!strings.Contains(string(state), "note=Use a phone with Tailscale on\n") {
			t.Fatalf("state: %s", state)
		}
		if row := a.device(q2spot.Request{Op: "menu"}).Rows[0]; !strings.HasPrefix(row.Subtitle, "https://q2-pod.tail1234.ts.net:8030 · PIN ") {
			t.Fatalf("row: %+v", row)
		}
	}
	code, _ := qr.Encode([]byte("https://q2-pod.tail1234.ts.net:8030/?k=" + a.set.Key))
	if rw := do(h, "GET", "/api/home/qr", "", c, false); rw.Body.String() != string(qrSVG(code)) {
		t.Fatal("a computer's code: not the tailnet's")
	}

	// Back to the Wi-Fi: the code is the Wi-Fi's again, the address kept.
	if rw := do(h, "POST", "/api/home", `{"prefer":"wifi"}`, c, true); rw.Code != 200 {
		t.Fatal(rw.Code)
	}
	if got = home(); got.Prefer != "wifi" || !got.TailnetConfirmed {
		t.Fatalf("%+v", got)
	}
	if q2.LocalIP() != "" {
		if state, _ := os.ReadFile(a.status.Path); !strings.Contains(string(state), "addr="+q2.LocalIP()+":8030\n") {
			t.Fatalf("state: %s", state)
		}
	}
}

// Use Tailscale with the Tailscale app not sharing pages: Deck turns its sharing on, in its settings,
// the rest kept, and says the app takes it at its next start, until a page reaches Deck there.
func TestUseTailscaleTurnsSharingOn(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	a.port = 8030
	tailscaleCard(t, a.opts.card, "hostname=den\r\nports=4533\nlogs=on\napps=off\n", true)
	was := lookupTailnet
	t.Cleanup(func() { lookupTailnet = was })
	lookupTailnet = func(string) (string, error) { return "100.101.102.103", nil }
	a.guess.reset()
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.Tailscale != "installed" || len(got.TailnetTry) != 0 {
		t.Fatalf("before: %+v", got)
	}
	do(h, "POST", "/api/home", `{"prefer":"tailnet"}`, c, true) // not agreed to: the app's settings stay
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.Tailscale != "installed" || got.Prefer != "tailnet" {
		t.Fatalf("without share: %+v", got)
	}
	rw := do(h, "POST", "/api/home", `{"prefer":"tailnet","share":true}`, c, true)
	got := homeOf(t, rw.Body.String())
	if rw.Code != 200 || got.Tailscale != "restart" || got.Prefer != "tailnet" ||
		!got.TailscaleOnline || strings.Join(got.TailnetTry, " ") != "https://den.tail1234.ts.net:8030 http://den:8030 http://den-1:8030 http://den-2:8030 http://100.101.102.103:8030 http://den.tail1234.ts.net:8030" {
		t.Fatalf("on: %d %s", rw.Code, rw.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(a.opts.card, ".tailscale", "settings")); string(b) != "hostname=den\nports=4533\nlogs=on\napps=on\nhttps=on\n" {
		t.Fatalf("Tailscale's settings: %q", b)
	}
	// Any request through the tailnet says the app shares Deck now.
	r := httptest.NewRequest("GET", "/api/hello", nil)
	r.Host = "100.101.102.103:8030"
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got := homeOf(t, do(h, "GET", "/api/home", "", c, false).Body.String()); got.Tailscale != "sharing" {
		t.Fatalf("after a request through the tailnet: %+v", got)
	}
	// A page reached Deck at the IP (no certificate): kept, offered, and looked at after the HTTPS
	// name, whose icon would open with the Q2 out of reach.
	got = homeOf(t, do(h, "POST", "/api/home", `{"tailnet":"http://100.101.102.103:8030"}`, c, true).Body.String())
	if got.Tailscale != "sharing" || !got.TailnetConfirmed || *got.Tailnet != "http://100.101.102.103:8030" ||
		strings.Join(got.TailnetTry, " ") != "https://den.tail1234.ts.net:8030 http://100.101.102.103:8030 http://den:8030 http://den-1:8030 http://den-2:8030 http://den.tail1234.ts.net:8030" {
		t.Fatalf("reached: %+v", got)
	}
	// Then at the HTTPS name: first, once.
	got = homeOf(t, do(h, "POST", "/api/home", `{"tailnet":"https://den.tail1234.ts.net:8030"}`, c, true).Body.String())
	if !got.TailnetConfirmed || *got.Tailnet != "https://den.tail1234.ts.net:8030" ||
		strings.Join(got.TailnetTry, " ") != "https://den.tail1234.ts.net:8030 http://den:8030 http://den-1:8030 http://den-2:8030 http://100.101.102.103:8030 http://den.tail1234.ts.net:8030" {
		t.Fatalf("reached over HTTPS: %+v", got)
	}
	// Wi-Fi again leaves the Tailscale app's sharing as it is: other apps may use it.
	do(h, "POST", "/api/home", `{"prefer":"wifi"}`, c, true)
	if b, _ := os.ReadFile(filepath.Join(a.opts.card, ".tailscale", "settings")); !strings.Contains(string(b), "apps=on") {
		t.Fatal("sharing turned off")
	}
}

func TestSmartWiFi(t *testing.T) {
	was := q2podConfig
	t.Cleanup(func() { q2podConfig = was })
	q2podConfig = filepath.Join(t.TempDir(), "config.ini")
	if smartWiFi() != nil {
		t.Fatal("no file: not known")
	}
	for text, want := range map[string]bool{
		"[SYSSET]\nWIFI=1\n[Q2POD]\nWHEELSENSITIVITY=50\nSMARTWIFI=1\n": true,
		"[SYSSET]\r\nWIFI=1\r\n[Q2POD]\r\nSMARTWIFI = 1\r\n":            true,
		"[Q2POD]\nSMARTWIFI=0\n":                                        false,
		"[SYSSET]\nSMARTWIFI=1\n[Q2POD]\nAIRVOL=50\n":                   false, // another section's
		"[SYSSET]\nWIFI=1\n":                                            false, // never set: off
	} {
		os.WriteFile(q2podConfig, []byte(text), 0o644)
		if got := smartWiFi(); got == nil || *got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
