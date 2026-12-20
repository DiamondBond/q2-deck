// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// q2-deck is Deck, a Q2 Pod card app: turned on from the Q2's Library → Apps (or by Q2 Pod as Wi-Fi
// connects, with Start with Wi-Fi), it serves a remote to a phone, tablet or computer on the same
// Wi-Fi, opened from the QR code (or the address and PIN) the Q2 shows, and found again at
// q2deck.local (internal/mdns), so a Home Screen icon keeps working (home.go). The page shows what
// plays and controls it through the firmware's player interface (internal/player, docs/firmware.md),
// and browses and searches the card's music, which Deck reads itself (internal/library). It runs from
// the card's .deck folder (copied to /tmp first, so the card is never kept busy), and stops by itself
// after 15 minutes with no page open. The Q2 glue follows q2-filebrowser's (MIT); -sim plays a
// stand-in firmware for working on a computer.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/DiamondBond/q2-deck/internal/art"
	"github.com/DiamondBond/q2-deck/internal/ble"
	"github.com/DiamondBond/q2-deck/internal/library"
	"github.com/DiamondBond/q2-deck/internal/live"
	"github.com/DiamondBond/q2-deck/internal/mdns"
	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
	"github.com/DiamondBond/q2-deck/internal/qr"
	"github.com/DiamondBond/q2-deck/internal/screen"
	"github.com/DiamondBond/q2-deck/internal/sim"
	"github.com/DiamondBond/q2-eq-studio/studio"
)

const (
	id      = "deck"
	name    = "Deck"
	version = "1.5.2"
	holdFor = 2 * time.Minute // a command this recent keeps the Q2 out of standby
)

// settings is .deck/config.json.
type settings struct {
	Key  string `json:"web_key"` // the QR code's: signs a page in
	ID   string `json:"id"`      // not secret: tells a page an address it looks at is this Deck (home.go)
	PIN  string `json:"pin"`     // the Q2's screen's, typed with the address
	Host string `json:"host"`    // the .local name's first label (home.go): kept, so an icon finds it again
	// Q2 Pod starts Deck when Wi-Fi connects (q2app's wifi=1, home.go), and Deck doesn't stop when idle.
	WiFi bool `json:"start_with_wifi,omitempty"`
	// Keep Wi-Fi On: with Start with Wi-Fi, Deck asks Q2 Pod's Smart Wi-Fi to leave Wi-Fi on while it
	// runs (wifi_hold=1 in the status file, caps word wifihold). Off, Smart Wi-Fi turns it off as before.
	KeepWiFi bool `json:"keep_wifi,omitempty"`
	// Deck's address on the tailnet, once a page has reached it there (tailnet.go), and whether Deck
	// opens there: "tailnet", or "" for the Wi-Fi's.
	Tailnet string `json:"tailnet,omitempty"`
	Prefer  string `json:"prefer,omitempty"`
	// The iPhone's Deck Hotspot shortcut is made (hotspot.js): every address's card offers it.
	Hotspot bool `json:"hotspot_button,omitempty"`
}

// options are where things are: the card and /tmp on the Q2, folders of one's own on a computer.
type options struct {
	dir, card, tmp string
	web            string // the page's files from this folder rather than the binary's
	fb             string // the framebuffer the screen mirror reads
	host           string // the .local name, over config.json's; "off" for none
	port           int
	sim            bool
	idle           time.Duration // unused this long, the app stops; 0 never
	accent         string        // -sim's accent colour, "rrggbb"; "" for none
}

type app struct {
	opts   options
	status *q2.State
	lib    *library.Library
	bridge *player.Bridge
	bt     *ble.Remote
	eq     *studio.Bridge // the firmware's live EQ, for EQ Studio's editor (web.go)
	hub    *live.Hub
	art    *art.Cache
	sim    *sim.Sim
	mirror *screen.Mirror
	mdns   *mdns.Responder // nil with -host off
	boot   string          // this run's: tells the page the .local name is this Deck (home.go)
	guess  guesses         // the Tailscale address as the Tailscale app's files have it (tailnet.go)
	browse string
	port   int
	ln     net.Listener
	srv    *http.Server

	save    sync.Mutex // config.json's: one write at a time, the newest settings last (persist)
	mu      sync.Mutex
	set     settings
	used    time.Time // a page or the Q2's, last
	cmdAt   time.Time // a command, last
	streams int       // event streams open
	addr    string    // ip:port, "" without Wi-Fi
	link    string    // the page's address the Q2 shows: http://addr, or the tailnet's preferred
	shared  time.Time // when Use Tailscale turned on the Tailscale app's sharing, until a page reaches Deck there
	qrFor   string
	qrHex   string
	qrSize  int

	pub   sync.Mutex // publish's
	shown shownPlayback

	quit chan struct{}
	once sync.Once
	wg   sync.WaitGroup
}

func main() {
	var o options
	flag.StringVar(&o.dir, "dir", "/mnt/mmc/.deck", "the app's folder on the card")
	flag.StringVar(&o.card, "card", "/mnt/mmc", "the card's mount point: the music")
	flag.StringVar(&o.tmp, "tmp", "/tmp", "the folder of the files Q2 Pod reads and writes")
	flag.StringVar(&o.web, "web", "", "serve the page from this folder (for working on it)")
	flag.StringVar(&o.fb, "fb", "/dev/fb0", "the framebuffer the screen mirror reads (-sim draws its own)")
	flag.IntVar(&o.port, "port", 8030, "the page's port (the next free one if taken)")
	flag.StringVar(&o.host, "host", "", "the .local name (q2deck.local): config.json's, else q2deck (-sim: q2deck-sim); off for none")
	flag.BoolVar(&o.sim, "sim", false, "play a stand-in Q2 Pod player in -tmp, for a computer")
	flag.DurationVar(&o.idle, "idle", 15*time.Minute, "stop after this long with no page open (0: never; -sim: never unless set)")
	accent := flag.String("accent", "", "-sim's accent colour, rrggbb (447cdd is Cobalt); none by default")
	flag.Parse()
	if *accent != "" {
		var ok bool
		if o.accent, ok = player.Accent(*accent); !ok {
			fmt.Fprintln(os.Stderr, "q2-deck: -accent is six hex digits, rrggbb")
			os.Exit(2)
		}
	}
	if o.sim && !flagSet("idle") {
		o.idle = 0
	}
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(48 << 20)
	q2.Card = o.card
	if o.sim {
		q2podConfig = filepath.Join(o.tmp, "config.ini") // Q2 Pod's settings, as a -sim run has them
		resolvConf = filepath.Join(o.tmp, "resolv.conf") // and the Tailscale app's search domain
		os.MkdirAll(o.dir, 0o755)
		os.MkdirAll(o.tmp, 0o755)
	}
	a, err := start(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "q2-deck:", err)
		os.Exit(1)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() { <-sig; a.shutdown() }()
	a.run()
}

func flagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// tmpFile is /tmp/q2-deck<suffix>.
func (o options) tmpFile(suffix string) string { return filepath.Join(o.tmp, "q2-"+id+suffix) }

// newApp is the app with its settings and parts, not yet running.
func newApp(o options) *app {
	a := &app{
		opts:   o,
		status: &q2.State{Path: o.tmpFile(".state")},
		browse: o.tmpFile(".browse.sock"),
		set:    loadSettings(o.dir, defaultHost(o)),
		boot:   q2.Key(12),
		used:   time.Now(), // turned on counts as used
		hub:    live.New("connected", "playback", "track", "volume", "output", "modes", "heart", "accent", "queue"),
		art:    art.NewCache(filepath.Join(o.dir, "art")),
		eq:     studio.NewBridge(o.tmp, id),
		quit:   make(chan struct{}),
	}
	a.bridge = player.New(player.FilesIn(o.tmp, id), a.publish)
	a.bt = ble.New("Deck "+a.set.ID[:4], a.bluetoothState, a.bluetoothCommand)
	a.lib = library.New(o.card, filepath.Join(o.dir, "library.cache"), a.libraryChanged)
	if o.sim {
		a.sim = sim.New(player.FilesIn(o.tmp, id), &simLibrary{l: a.lib})
		a.sim.Accent = o.accent
		a.sim.EQ, a.sim.EQDone = a.eq.Req, a.eq.Done
	}
	a.mirror = screen.NewMirror(a.openScreen, func() bool { return a.bridge.Snapshot().Screen == "off" })
	a.mdns = a.newResponder()
	a.publish()
	a.libraryChanged()
	return a
}

func start(o options) (*app, error) {
	a := newApp(o)
	// An EQ request left by a run that ended without its clean exit is never sent now.
	os.Remove(a.eq.Req)
	os.Remove(a.eq.Done)
	if a.ln, a.port = listen(o.port); a.ln == nil {
		return nil, fmt.Errorf("no port for the page from %d", o.port)
	}
	a.srv = &http.Server{Handler: newWeb(a), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	a.keepWiFi() // an App Store update brings the shipped q2app back
	go a.srv.Serve(a.ln)
	a.writeState() // the code there before the browse socket answers: Q2 Pod opens it then
	go q2spot.Serve(a.browse, a.device)
	if a.mdns != nil {
		a.goRun(a.mdns.Run)
	}
	a.goRun(a.lib.Run)
	a.goRun(a.bridge.Run)
	a.goRun(a.bt.Run)
	a.goRun(a.art.Run)
	if a.sim != nil {
		a.goRun(a.sim.Run)
	}
	addr := a.addr
	if addr == "" {
		addr = fmt.Sprintf("localhost:%d", a.port)
	}
	fmt.Fprintf(os.Stderr, "q2-deck: http://%s/?k=%s (PIN %s)\n", addr, a.set.Key, a.set.PIN) // for a computer's run
	return a, nil
}

// goRun runs f until the app quits; shutdown waits for it.
func (a *app) goRun(f func(stop <-chan struct{})) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		f(a.quit)
	}()
}

// loadSettings reads config.json, making the key, PIN and .local name the first time; they stay, so
// a page signed in once stays signed in, and an icon on a Home Screen finds the same name.
func loadSettings(dir, host string) settings {
	var s settings
	path := filepath.Join(dir, "config.json")
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	if len(s.Key) < 12 || len(s.PIN) != 6 || !mdns.ValidHost(s.Host) || len(s.ID) < 12 {
		if len(s.Key) < 12 {
			s.Key = q2.Key(12)
		}
		if len(s.ID) < 12 {
			s.ID = q2.Key(12)
		}
		if len(s.PIN) != 6 {
			s.PIN = q2.PIN(6)
		}
		if !mdns.ValidHost(s.Host) {
			s.Host = host
		}
		saveSettings(dir, s) // without the card folder they last this run only
	}
	return s
}

func saveSettings(dir string, s settings) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	return q2.WriteFile(filepath.Join(dir, "config.json"), b)
}

// persist writes the settings as they stand to config.json. Every write after the start goes through
// it: the snapshot is taken inside the lock, so a write that waits never lands an older one last.
func (a *app) persist() error {
	a.save.Lock()
	defer a.save.Unlock()
	a.mu.Lock()
	s := a.set
	a.mu.Unlock()
	return saveSettings(a.opts.dir, s)
}

// listen takes port, or the next free of the nine after it.
func listen(port int) (net.Listener, int) {
	for p := port; p < port+10; p++ {
		if l, err := net.Listen("tcp4", fmt.Sprintf(":%d", p)); err == nil {
			return l, p
		}
	}
	return nil, 0
}

// touch notes a use; a command also holds standby off a while.
func (a *app) touch(command bool) {
	a.mu.Lock()
	a.used = time.Now()
	if command {
		a.cmdAt = a.used
	}
	a.mu.Unlock()
}

// stream notes an event stream opening (+1) or closing (-1): an open one counts as use.
func (a *app) stream(d int) {
	a.mu.Lock()
	a.streams += d
	a.used = time.Now()
	a.mu.Unlock()
}

func (a *app) shutdown() { a.once.Do(func() { close(a.quit) }) }

// run writes the status file every second and stops by itself once unused for opts.idle.
func (a *app) run() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.quit:
			a.srv.Close() // ends the event streams too
			done := make(chan struct{})
			go func() { a.wg.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
			a.status.Remove()
			f := player.FilesIn(a.opts.tmp, id)
			for _, p := range []string{a.browse, f.Request, f.Done, f.List, a.eq.Req, a.eq.Done} {
				os.Remove(p)
			}
			return
		case <-t.C:
			a.writeState()
			a.mu.Lock()
			if a.streams > 0 {
				a.used = time.Now()
			}
			idle := time.Since(a.used)
			a.mu.Unlock()
			if a.opts.idle > 0 && idle > a.opts.idle && !a.followsWiFi() {
				a.shutdown()
			}
		}
	}
}

// writeState is what the Q2 reads (addon.c's qr_open and poll_one): the page's address, PIN and QR
// code, whether to hold standby off, and whether to hold Wi-Fi on (Keep Wi-Fi On, home.go).
// Preferring Tailscale (tailnet.go), the code is the tailnet's address, which a phone with Tailscale
// on reaches from anywhere.
func (a *app) writeState() {
	ip := q2.LocalIP()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.addr, a.link = "", ""
	url, shown, note := "", "", "Use a phone on the same Wi-Fi"
	if ip != "" {
		a.addr = fmt.Sprintf("%s:%d", ip, a.port)
		a.link = "http://" + a.addr
		if a.set.Prefer == "tailnet" && a.set.Tailnet != "" {
			a.link, note = a.set.Tailnet, "Use a phone with Tailscale on"
		}
		url = a.link + "/?k=" + a.set.Key
		_, shown, _ = strings.Cut(a.link, "://")
	}
	if url != a.qrFor {
		a.qrFor, a.qrHex, a.qrSize = url, "", 0
		if c, err := qr.Encode([]byte(url)); url != "" && err == nil {
			a.qrHex, a.qrSize = c.Hex(), c.Size
		}
	}
	hold := "0"
	if !a.cmdAt.IsZero() && time.Since(a.cmdAt) < holdFor {
		hold = "1"
	}
	wifiHold := "0"
	if a.set.WiFi && a.set.KeepWiFi {
		wifiHold = "1"
	}
	a.status.Write(map[string]string{"addr": shown, "pin": a.set.PIN, "qr": a.qrHex,
		"qrsize": fmt.Sprint(a.qrSize), "note": note, "hold": hold, "wifi_hold": wifiHold})
}
