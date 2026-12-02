// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

// Deck through Tailscale. With Tailscale for Q2 Pod (github.com/js-surya/q2-tailscale) on the card and
// its Q2 Apps on Tailscale on, Deck's page is also at the Q2's Tailscale address, on Deck's port:
// https://<name>.<tailnet>.ts.net:8030 with its Use HTTPS, else http://<Tailscale IP>:8030. That works
// wherever the phone has Tailscale on, so Settings can make it the address Deck opens at (Prefer):
// the Q2's code holds it, a page elsewhere moves there when the phone reaches it, and an icon is added
// from there.
//
// Deck can't ask the Tailscale app for the address (its socket is root's, Deck isn't), so it guesses
// it from what that app leaves readable (its settings on the card, its search domain in
// /etc/resolv.conf), and keeps one only once a page has reached Deck there: the page says so, from
// that address or from a look at it.

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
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

// tailnetHost is whether host (no port) is a Tailscale address: a ts.net name or a 100.64/10 IP.
func tailnetHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return tailnetIP(ip)
	}
	return strings.HasSuffix(strings.ToLower(host), ".ts.net") && len(host) > len(".ts.net")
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

// tailnetGuess is where Deck's page should be on the tailnet, by the Tailscale app's settings: its
// ts.net name over HTTPS, its IP over plain HTTP; "" while it isn't sharing or isn't connected.
func tailnetGuess(card string, port int) string {
	t := readTailscaleApp(card)
	suffix := tailnetSuffix()
	if !t.sharing || suffix == "" {
		return ""
	}
	name := t.hostname + "." + suffix
	if t.https {
		return fmt.Sprintf("https://%s:%d", name, port)
	}
	ip, err := lookupTailnet(name)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("http://%s:%d", ip, port)
}

// guesses keeps tailnetGuess for half a minute: the CSP asks for it with every request.
type guesses struct {
	mu   sync.Mutex
	at   time.Time
	last string
}

func (g *guesses) get(card string, port int) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Since(g.at) > 30*time.Second {
		g.last, g.at = tailnetGuess(card, port), time.Now()
	}
	return g.last
}

// tailnet is the Tailscale address to offer: the one a page reached, else the guess; and whether a
// page has reached it.
func (a *app) tailnet() (origin string, confirmed bool) {
	a.mu.Lock()
	kept := a.set.Tailnet
	a.mu.Unlock()
	if kept != "" {
		return kept, true
	}
	return a.guess.get(a.opts.card, a.port), false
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
	s := a.set
	a.mu.Unlock()
	saveSettings(a.opts.dir, s)
	a.writeState()
	return true
}
