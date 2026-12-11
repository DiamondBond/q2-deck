// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

// Deck on a Home Screen. A page added to a phone's Home Screen is tied to the address it was added
// from, and the QR code's is the Q2's IP, which the next router or hotspot changes. So Deck also
// answers at a name, q2deck.local (internal/mdns), the same on any Wi-Fi: the page, opened at the
// IP, moves itself there (web/js/home.js), and what is added from there keeps working. Signed in,
// the manifest's start_url carries the key, so the icon signs itself in too. With Start with Wi-Fi,
// Q2 Pod starts Deck as the Q2 joins Wi-Fi (q2app's wifi=1), so the icon finds it without a visit to
// the Q2's Apps; Deck then stays on while Wi-Fi does instead of stopping when idle.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DiamondBond/q2-deck/internal/mdns"
	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/qr"
)

// defaultHost is the .local name a new config.json takes: -host's, else q2deck, or q2deck-sim for
// -sim, so a computer working on Deck doesn't take the name from a Q2 on the same network.
func defaultHost(o options) string {
	switch {
	case o.host != "" && o.host != "off" && mdns.ValidHost(o.host):
		return strings.ToLower(o.host)
	case o.sim:
		return "q2deck-sim"
	}
	return "q2deck"
}

// newResponder answers for -host's name, else config.json's; nil with -host off.
func (a *app) newResponder() *mdns.Responder {
	host := a.set.Host
	switch {
	case a.opts.host == "off":
		return nil
	case a.opts.host != "":
		host = defaultHost(a.opts)
	}
	return &mdns.Responder{
		Host: host,
		Addr: func() net.IP { return net.ParseIP(q2.LocalIP()) },
		Renamed: func(h string) {
			if a.opts.host != "" {
				return // -host's: not config.json's to keep
			}
			a.mu.Lock()
			a.set.Host = h
			a.mu.Unlock()
			if err := a.persist(); err != nil {
				fmt.Fprintf(os.Stderr, "q2-deck: config.json: %v\n", err)
			}
		},
		Logf: func(format string, args ...any) { fmt.Fprintf(os.Stderr, "q2-deck: "+format+"\n", args...) },
	}
}

// localAddr is the page's address at its .local name while that is answered ("q2deck.local:8030"),
// else "".
func (a *app) localAddr() string {
	if a.mdns == nil {
		return ""
	}
	name := a.mdns.Name()
	if name == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", name, a.port)
}

// followsWiFi is whether Q2 Pod starts and stops Deck with Wi-Fi: chosen, and a firmware that does it.
func (a *app) followsWiFi() bool {
	a.mu.Lock()
	on := a.set.WiFi
	a.mu.Unlock()
	return on && a.bridge.Has("wifi")
}

// keepWiFi makes q2app say what config.json does, as an update of the app replaces q2app (Start
// with Wi-Fi; Keep Wi-Fi On is setKeepWiFi).
func (a *app) keepWiFi() {
	a.mu.Lock()
	on := a.set.WiFi
	a.mu.Unlock()
	if q2appWiFi(a.opts.dir) != on {
		setQ2appWiFi(a.opts.dir, on)
	}
}

// setWiFi turns Start with Wi-Fi on or off: config.json, then q2app, which Q2 Pod reads at its next
// look at the card's apps (Wi-Fi connecting, or a visit to Library → Apps).
func (a *app) setWiFi(on bool) error {
	a.mu.Lock()
	a.set.WiFi = on
	a.mu.Unlock()
	if err := a.persist(); err != nil {
		return err
	}
	a.save.Lock() // two switches at once: one write at a time, the last one's state
	defer a.save.Unlock()
	a.mu.Lock()
	on = a.set.WiFi
	a.mu.Unlock()
	return setQ2appWiFi(a.opts.dir, on)
}

// setKeepWiFi turns Keep Wi-Fi On on or off: config.json, then the status file the Q2 reads.
func (a *app) setKeepWiFi(on bool) error {
	a.mu.Lock()
	a.set.KeepWiFi = on
	a.mu.Unlock()
	if err := a.persist(); err != nil {
		return err
	}
	a.writeState()
	return nil
}

// q2appWiFi is whether dir/q2app has wifi=1.
func q2appWiFi(dir string) bool {
	b, _ := os.ReadFile(filepath.Join(dir, "q2app"))
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, _ := strings.Cut(strings.TrimRight(line, "\r"), "="); strings.TrimSpace(k) == "wifi" {
			return strings.TrimSpace(v) == "1"
		}
	}
	return false
}

// setQ2appWiFi puts wifi=1 in dir/q2app, or takes the wifi line out, the other lines as they were.
// No q2app (a computer's run): nothing to do.
func setQ2appWiFi(dir string, on bool) error {
	path := filepath.Join(dir, "q2app")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		if k, _, _ := strings.Cut(line, "="); strings.TrimSpace(k) == "wifi" || len(b) == 0 {
			continue
		}
		out = append(out, line)
	}
	if on {
		out = append(out, "wifi=1")
	}
	text := strings.Join(out, "\n") + "\n"
	if text == string(b) {
		return nil
	}
	return q2.WriteFile(path, []byte(text))
}

// hello is public: which app this is, this Deck's id (kept, not secret) and this run's mark, for the
// page to know an address it looks at (the .local name, a tailnet's) reaches this Deck before it moves
// there: another device could answer for the name. Any page may ask.
func (w *web) hello(rw http.ResponseWriter, r *http.Request) {
	w.a.mu.Lock()
	deck := w.a.set.ID
	w.a.mu.Unlock()
	rw.Header().Set("Access-Control-Allow-Origin", "*")
	reply(rw, http.StatusOK, map[string]string{"app": id, "boot": w.a.boot, "id": deck})
}

// homeJSON is GET /api/home's answer (docs/api.md, Home Screen).
type homeJSON struct {
	Local         *string `json:"local"` // "q2deck.local:8030", null while the name isn't answered
	URL           *string `json:"url"`   // the address there that signs in
	Boot          string  `json:"boot"`
	ID            string  `json:"id"` // this Deck's, as /api/hello says it
	StartWithWiFi bool    `json:"startWithWifi"`
	FollowsWiFi   bool    `json:"followsWifi"` // the firmware starts card apps with Wi-Fi (caps: wifi)
	KeepWiFi      bool    `json:"keepWifi"`
	HoldsWiFi     bool    `json:"holdsWifi"` // the firmware keeps Wi-Fi on for an app that asks (caps: wifihold)
	// Tailscale (tailnet.go): "none", "installed" (not sharing apps' pages), "restart" (Use Tailscale
	// turned sharing on; the app takes it at its next start) or "sharing"; Deck's address there,
	// reached by a page (confirmed) or guessed, every address to look at, the sign-in address; and the
	// preference.
	Tailscale        string   `json:"tailscale"`
	TailscaleOnline  bool     `json:"tailscaleConnected"` // the Q2's Tailscale is signed in and connected
	Tailnet          *string  `json:"tailnet"`
	TailnetConfirmed bool     `json:"tailnetConfirmed"`
	TailnetTry       []string `json:"tailnetTry"`
	TailnetURL       *string  `json:"tailnetUrl"`
	Prefer           string   `json:"prefer"` // "wifi" or "tailnet"
	// Q2 Pod's Smart Wi-Fi, null where it can't be read: on, the Q2 stops looking for a hotspot.
	SmartWiFi *bool `json:"smartWifi"`
	// The phone's Deck Hotspot shortcut is made: kept here, so a page at any address has the button.
	HotspotButton bool `json:"hotspotButton"`
}

func (w *web) homeState() homeJSON {
	w.a.mu.Lock()
	key, on, keep, prefer, shared, deck, hotspot := w.a.set.Key, w.a.set.WiFi, w.a.set.KeepWiFi, w.a.set.Prefer, w.a.shared, w.a.set.ID, w.a.set.Hotspot
	w.a.mu.Unlock()
	h := homeJSON{Boot: w.a.boot, ID: deck, StartWithWiFi: on, FollowsWiFi: w.a.bridge.Has("wifi"), KeepWiFi: keep,
		HoldsWiFi: w.a.bridge.Has("wifihold"), Tailscale: "none", Prefer: "wifi", TailscaleOnline: tailnetConnected(), HotspotButton: hotspot}
	if addr := w.a.localAddr(); addr != "" {
		url := "http://" + addr + "/?k=" + key
		h.Local, h.URL = &addr, &url
	}
	switch t := readTailscaleApp(w.a.opts.card); {
	case t.sharing && !shared.IsZero():
		h.Tailscale = "restart"
	case t.sharing:
		h.Tailscale = "sharing"
	case t.installed:
		h.Tailscale = "installed"
	}
	h.SmartWiFi = smartWiFi()
	h.TailnetTry = w.a.tailnetTry()
	if h.TailnetTry == nil {
		h.TailnetTry = []string{}
	}
	if origin, confirmed := w.a.tailnet(); origin != "" {
		url := origin + "/?k=" + key
		h.Tailnet, h.TailnetConfirmed, h.TailnetURL = &origin, confirmed, &url
	}
	if prefer == "tailnet" {
		h.Prefer = "tailnet"
	}
	return h
}

func (w *web) home(rw http.ResponseWriter, r *http.Request) {
	reply(rw, http.StatusOK, w.homeState())
}

// setHome takes any of {"startWithWifi": bool}, {"keepWifi": bool}, {"tailnet": origin}, a
// Tailscale address a page has reached Deck at, {"prefer": "wifi" | "tailnet"}: Tailscale, with {"share": true}, turns on the Tailscale app's
// sharing where it is off, and takes over the Q2's code once a page has reached Deck there; and
// {"hotspotButton": bool}, the phone's hotspot shortcut made. It answers the state.
func (w *web) setHome(rw http.ResponseWriter, r *http.Request) {
	var body struct {
		StartWithWiFi *bool   `json:"startWithWifi"`
		KeepWiFi      *bool   `json:"keepWifi"`
		Tailnet       *string `json:"tailnet"`
		Prefer        *string `json:"prefer"`
		Share         bool    `json:"share"` // the person said yes to sharing every card app's page
		Hotspot       *bool   `json:"hotspotButton"`
	}
	err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 2048)).Decode(&body)
	switch {
	case err != nil || (body.StartWithWiFi == nil && body.KeepWiFi == nil && body.Tailnet == nil && body.Prefer == nil && body.Hotspot == nil):
		refuse(rw, http.StatusBadRequest, "startWithWifi, keepWifi, tailnet, prefer or hotspotButton")
		return
	case body.Prefer != nil && *body.Prefer != "wifi" && *body.Prefer != "tailnet":
		refuse(rw, http.StatusBadRequest, "prefer is wifi or tailnet")
		return
	}
	if body.Tailnet != nil && !w.a.keepTailnet(*body.Tailnet) {
		refuse(rw, http.StatusBadRequest, "That isn't Deck's address on a tailnet")
		return
	}
	if body.Prefer != nil {
		if t := readTailscaleApp(w.a.opts.card); *body.Prefer == "tailnet" && body.Share && t.installed && !t.sharing {
			if err := shareOnTailnet(w.a.opts.card); err != nil {
				refuse(rw, http.StatusInternalServerError, "Tailscale's settings couldn't be written")
				return
			}
			w.a.mu.Lock()
			w.a.shared = time.Now()
			w.a.mu.Unlock()
			w.a.guess.reset()
		}
		w.a.mu.Lock()
		w.a.set.Prefer = strings.TrimPrefix(*body.Prefer, "wifi") // "" for Wi-Fi, as config.json leaves it
		w.a.mu.Unlock()
		if err := w.a.persist(); err != nil {
			refuse(rw, http.StatusInternalServerError, "The card couldn't be written")
			return
		}
		w.a.writeState() // the Q2's code: the address now preferred
	}
	if body.Hotspot != nil {
		w.a.mu.Lock()
		w.a.set.Hotspot = *body.Hotspot
		w.a.mu.Unlock()
		if err := w.a.persist(); err != nil {
			refuse(rw, http.StatusInternalServerError, "The card couldn't be written")
			return
		}
	}
	if body.StartWithWiFi != nil {
		if err := w.a.setWiFi(*body.StartWithWiFi); err != nil {
			refuse(rw, http.StatusInternalServerError, "The card couldn't be written")
			return
		}
	}
	if body.KeepWiFi != nil {
		if err := w.a.setKeepWiFi(*body.KeepWiFi); err != nil {
			refuse(rw, http.StatusInternalServerError, "The card couldn't be written")
			return
		}
	}
	reply(rw, http.StatusOK, struct {
		OK bool `json:"ok"`
		homeJSON
	}{true, w.homeState()})
}

// homeQR is a QR code, in SVG, of the address that signs a phone in, for Settings on a computer:
// the tailnet's when Deck prefers it, else the .local name's while it is answered, else the Q2's
// Wi-Fi address; with ?here=http or https, the address the page itself is at (a tailnet's, which the
// phone reaches the same way).
func (w *web) homeQR(rw http.ResponseWriter, r *http.Request) {
	w.a.mu.Lock()
	key, addr, prefer, tailnet := w.a.set.Key, w.a.addr, w.a.set.Prefer, w.a.set.Tailnet
	w.a.mu.Unlock()
	var base string
	switch here := r.URL.Query().Get("here"); {
	case here == "http" || here == "https":
		base = here + "://" + r.Host
	case prefer == "tailnet" && tailnet != "":
		base = tailnet
	case w.a.localAddr() != "":
		base = "http://" + w.a.localAddr()
	case addr != "":
		base = "http://" + addr
	default:
		refuse(rw, http.StatusNotFound, "The Q2 isn't on Wi-Fi")
		return
	}
	c, err := qr.Encode([]byte(base + "/?k=" + key))
	if err != nil {
		refuse(rw, http.StatusInternalServerError, "The address is too long for a code")
		return
	}
	rw.Header().Set("Content-Type", "image/svg+xml")
	rw.Header().Set("Cache-Control", "no-store")
	rw.Write(qrSVG(c))
}

// qrSVG draws c black on white with its four-module quiet zone, a 1×1 square a dark module.
func qrSVG(c *qr.Code) []byte {
	n := c.Size + 8
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y, row := range c.Modules {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.Bytes()
}

// manifest is web/manifest.webmanifest, its start_url carrying the key for a signed-in page, so
// the icon added from it signs in by itself (iOS before 17.2 gives an added icon none of Safari's
// cookies). Asked with the cookie only when the page's link says crossorigin="use-credentials".
func (w *web) manifest(rw http.ResponseWriter, r *http.Request) {
	base, ok := w.files.read("manifest.webmanifest")
	var m map[string]any
	if !ok || json.Unmarshal(base, &m) != nil {
		http.NotFound(rw, r)
		return
	}
	if w.authed(r) {
		w.a.mu.Lock()
		m["start_url"] = "/?k=" + w.a.set.Key
		w.a.mu.Unlock()
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(m)
	h := rw.Header()
	h.Set("Content-Type", "application/manifest+json")
	h.Set("Cache-Control", "no-store") // it differs by who asks
	rw.Write(b.Bytes())
}

// csp is the page's policy. Its look for this Deck elsewhere (the .local name, the tailnet's names,
// short and long, and IPs, which change as Use Tailscale turns sharing on, after the page has loaded)
// may go to any host on Deck's port: GET /api/hello, which the page sends no cookie to.
func (w *web) csp() string {
	connect := fmt.Sprintf("'self' http://*:%d https://*:%d", w.a.port, w.a.port)
	return "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src blob:; " +
		"connect-src " + connect + "; manifest-src 'self'; font-src 'self'; worker-src 'self'; frame-src 'self'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}
