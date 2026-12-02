// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"errors"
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
		"http://100.128.0.1:8030":               "", // past 100.64/10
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
	if g := tailnetGuess(card, 8030); g != "" {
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
		{"hostname=q2-pod\nports=\napps=on\nhttps=on\n", true, "https://q2-pod.tail1234.ts.net:8030"},
		{"hostname=Den\napps=on\n", true, "http://100.101.102.103:8030"}, // plain HTTP: its IP
		{"hostname=q2-pod\napps=on\n", true, ""},                         // a name that doesn't resolve
		{"hostname=q2-pod\nhttps=on\n", true, ""},                        // not sharing apps' pages
		{"hostname=q2-pod\napps=on\nhttps=on\n", false, ""},              // not connected: no search line
	} {
		tailscaleCard(t, card, c.settings, c.search)
		if g := tailnetGuess(card, 8030); g != c.want {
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
	if p := do(h, "GET", "/", "", nil, false).Header().Get("Content-Security-Policy"); !strings.Contains(p, " https://q2-pod.tail1234.ts.net:8030;") {
		t.Fatalf("the page may look there: %s", p)
	}

	// Not yet reached by a page: not preferred.
	if rw := do(h, "POST", "/api/home", `{"prefer":"tailnet"}`, c, true); rw.Code != 409 {
		t.Fatalf("prefer before reached: %d", rw.Code)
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
