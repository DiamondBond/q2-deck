// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

// Deck through Tailscale. With Tailscale for Q2 Pod (github.com/js-surya/q2-tailscale) on the card and
// its Q2 Apps on Tailscale on, Deck's page is also at the Q2's Tailscale address, on Deck's port:
// https://<name>.<tailnet>.ts.net:8030 with its Use HTTPS, else http://<Tailscale IP>:8030. That works
// wherever the phone has Tailscale on, so Settings' Use Tailscale makes it the address Deck opens at
// (Prefer): the Q2's code holds it, a page elsewhere moves there when the phone reaches it, and an
// icon is added from there. Turned on with the Tailscale app not sharing pages, it turns that on too,
// in the app's settings on the card, which the app reads as it starts (its next Wi-Fi connection).
//
// Deck can't ask the Tailscale app for the address (its socket is root's, Deck isn't), so it guesses
// it from what that app leaves readable (its settings on the card, its search domain in
// /etc/resolv.conf), and keeps one only once a page has reached Deck there: the page says so, from
// that address or from a look at it.

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/mdns"
	"github.com/DiamondBond/q2-deck/internal/q2"
)

// resolvConf is where the Tailscale app writes its search domain; tests point it elsewhere.
var resolvConf = "/etc/resolv.conf"

// lookupTailnet is name's Tailscale IP, through the Tailscale app's name server (resolv.conf's first).
var lookupTailnet = func(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, name+".")
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if ip, err := netip.ParseAddr(a); err == nil && tailnetIP(ip) {
			return a, nil
		}
	}
	return "", fmt.Errorf("%s: no Tailscale address", name)
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func tailnetIP(ip netip.Addr) bool { return ip.Is4() && cgnat.Contains(ip) }

// tailnetHost is whether host (no port) is a Tailscale address: a ts.net name, a 100.64/10 IP, or a
// machine's short name, one label, which only a search domain resolves (MagicDNS's, on a phone with
// Tailscale on).
func tailnetHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return tailnetIP(ip)
	}
	h := strings.ToLower(host)
	if !strings.Contains(h, ".") {
		return h != "localhost" && mdnsHost(h)
	}
	return strings.HasSuffix(h, ".ts.net") && len(h) > len(".ts.net")
}

// mdnsHost is whether s is one DNS label of a-z, 0-9 and -.
func mdnsHost(s string) bool { return mdns.ValidHost(s) }

// shortNames are the names Tailscale may have given the Q2 for hostname: its own, or with -1 or -2 when
// another machine had it.
func shortNames(hostname string) []string {
	return []string{hostname, hostname + "-1", hostname + "-2"}
}

// tailnetOrigin is origin made canonical when it is Deck's at a Tailscale address ("http(s)://host:port",
// port Deck's), else "".
func tailnetOrigin(origin string, port int) string {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.Fragment != "" || !tailnetHost(u.Hostname()) || u.Port() != strconv.Itoa(port) {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// tailscaleApp is what the card's Tailscale app says: installed, sharing card apps' pages (apps=on),
// over HTTPS (https=on), and the Q2's name on the tailnet (hostname=, q2-pod unless set).
type tailscaleApp struct {
	installed, sharing, https bool
	hostname                  string
}

func readTailscaleApp(card string) tailscaleApp {
	t := tailscaleApp{hostname: "q2-pod"}
	if _, err := os.Stat(filepath.Join(card, ".tailscale", "q2app")); err != nil {
		return t
	}
	t.installed = true
	b, _ := os.ReadFile(filepath.Join(card, ".tailscale", "settings"))
	for _, line := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimRight(line, "\r"), "=")
		switch v = strings.TrimSpace(v); strings.TrimSpace(k) {
		case "apps":
			t.sharing = v == "on"
		case "https":
			t.https = v == "on"
		case "hostname":
			if v != "" {
				t.hostname = strings.ToLower(v)
			}
		}
	}
	return t
}

// tailnetSuffix is the MagicDNS domain the Tailscale app put in resolv.conf ("tail1234.ts.net"), "" without.
func tailnetSuffix() string {
	b, _ := os.ReadFile(resolvConf)
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasSuffix(strings.TrimSpace(line), "# q2-tailscale") {
			continue
		}
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "search" && strings.HasSuffix(f[1], ".ts.net") {
			return strings.ToLower(f[1])
		}
	}
	return ""
}

// tailnetGuess is where Deck's page may be on the tailnet, by the Tailscale app's settings, likeliest
// first: its ts.net name over HTTPS when chosen and connected; its short names over plain HTTP (where
// the app serves pages without a certificate), which the phone's Tailscale resolves (MagicDNS) and no
// browser upgrades to HTTPS, as it may a ts.net name; its IP, where the Q2 can look its own name up;
// and its full name over plain HTTP, last. None while it isn't sharing apps' pages. The Q2 itself
// can't tell which works: its Tailscale app's name server knows every machine but itself, so a page
// looks at them all and Deck keeps the one it reached.
func tailnetGuess(card string, port int) []string {
	t := readTailscaleApp(card)
	if !t.sharing {
		return nil
	}
	suffix := tailnetSuffix()
	name := t.hostname + "." + suffix
	var out []string
	if t.https && suffix != "" {
		out = append(out, fmt.Sprintf("https://%s:%d", name, port))
	}
	for _, short := range shortNames(t.hostname) {
		out = append(out, fmt.Sprintf("http://%s:%d", short, port))
	}
	if suffix != "" {
		if ip, err := lookupTailnet(name); err == nil {
			out = append(out, fmt.Sprintf("http://%s:%d", ip, port))
		}
		out = append(out, fmt.Sprintf("http://%s:%d", name, port))
	}
	return out
}

// tailnetConnected is whether the Tailscale app is signed in and connected: its search domain is in
// resolv.conf while it is.
func tailnetConnected() bool { return tailnetSuffix() != "" }

// guesses keeps tailnetGuess for half a minute: the CSP asks for it with every request.
type guesses struct {
	mu   sync.Mutex
	at   time.Time
	last []string
}

// reset makes the next get look again.
func (g *guesses) reset() {
	g.mu.Lock()
	g.at = time.Time{}
	g.mu.Unlock()
}

func (g *guesses) get(card string, port int) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Since(g.at) > 30*time.Second {
		g.last, g.at = tailnetGuess(card, port), time.Now()
	}
	return g.last
}

// tailnet is the Tailscale address to offer: the one a page reached, else the likeliest guess; and
// whether a page has reached it.
func (a *app) tailnet() (origin string, confirmed bool) {
	a.mu.Lock()
	kept := a.set.Tailnet
	a.mu.Unlock()
	if kept != "" {
		return kept, true
	}
	if try := a.tailnetTry(); len(try) > 0 {
		return try[0], false
	}
	return "", false
}

// tailnetTry is every address a page may look for Deck at on the tailnet, likeliest first: the HTTPS
// name where the Tailscale app has Use HTTPS on and the one reached before isn't it, the one reached
// before, then the other guesses.
func (a *app) tailnetTry() []string {
	a.mu.Lock()
	kept := a.set.Tailnet
	a.mu.Unlock()
	guess := a.guess.get(a.opts.card, a.port)
	var out []string
	// The HTTPS name before a plain address kept: where it answers, an icon added there opens with
	// the Q2 out of reach (the service worker's), and says so.
	if len(guess) > 0 && strings.HasPrefix(guess[0], "https://") && !strings.HasPrefix(kept, "https://") {
		out = append(out, guess[0])
	}
	if kept != "" && (len(out) == 0 || kept != out[0]) {
		out = append(out, kept)
	}
	for _, g := range guess {
		if g != kept && (len(out) == 0 || g != out[0]) {
			out = append(out, g)
		}
	}
	return out
}

// shareOnTailnet turns on the Tailscale app's Q2 Apps on Tailscale, over HTTPS (which it uses only
// where the tailnet has HTTPS on), in its settings on the card, the other lines as they were. The app
// reads them as it starts. Its own page shows the switch on, and turns it off as ever.
func shareOnTailnet(card string) error {
	path := filepath.Join(card, ".tailscale", "settings")
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		k, _, _ := strings.Cut(strings.TrimRight(line, "\r"), "=")
		if k = strings.TrimSpace(k); k == "apps" || k == "https" || strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, strings.TrimRight(line, "\r"))
	}
	out = append(out, "apps=on", "https=on")
	return q2.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"))
}

// cameThroughTailnet notes a request that reached Deck at a Tailscale address: the Tailscale app shares
// Deck, so Use Tailscale's sharing waits for nothing more.
func (a *app) cameThroughTailnet(r *http.Request) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	if !tailnetHost(host) {
		return
	}
	a.mu.Lock()
	a.shared = time.Time{}
	a.mu.Unlock()
}

// q2podConfig is Q2 Pod's settings, which a card app may read but not write; tests point it elsewhere.
var q2podConfig = "/mnt/data/config.ini"

// smartWiFi is Q2 Pod's Smart Wi-Fi ([Q2POD] SMARTWIFI=1: Wi-Fi off after 5 minutes nothing needs it,
// and the Q2 looks for no network meanwhile, a phone's hotspot included); nil where it can't be read.
func smartWiFi() *bool {
	b, err := os.ReadFile(q2podConfig)
	if err != nil {
		return nil
	}
	on, section := false, ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToUpper(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && section == "Q2POD" && strings.EqualFold(strings.TrimSpace(k), "SMARTWIFI") {
			on = strings.TrimSpace(v) == "1"
		}
	}
	return &on
}

// keepTailnet keeps origin as reached by a page, when it is Deck's at a Tailscale address.
func (a *app) keepTailnet(origin string) bool {
	o := tailnetOrigin(origin, a.port)
	if o == "" {
		return false
	}
	a.mu.Lock()
	if a.set.Tailnet == o {
		a.mu.Unlock()
		return true
	}
	a.set.Tailnet = o
	a.shared = time.Time{} // reached: the Tailscale app shares Deck
	s := a.set
	a.mu.Unlock()
	saveSettings(a.opts.dir, s)
	a.writeState()
	return true
}
