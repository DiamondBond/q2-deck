// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
)

// Mixes are Mixtape's, when it is on the card: Deck runs its binary, q2-mixtape, with its
// mix verb (q2-mixtape's README, For other apps), which makes them with the code Mixtape's own pages
// use and prints them as JSON. A mix plays through the player interface as any songs do, and its
// Save as Playlist is Mixtape's own, so the file is the one Mixtape's page writes. A Mixtape whose
// q2app lacks mix=1 is too old to have the verb, and counts as none. With none, /api/mixes and
// /api/mix answer 404 and the page shows no Mixes.

// mixWait is how long a mix may take: Similar Artists' and ListenBrainz's ask the network.
var mixWait = time.Minute

// mixOne runs one verb at a time: each reads the whole library.
var mixOne sync.Mutex

// mixKey is a mix the page may ask for by its key, as the verb takes it.
var mixKey = regexp.MustCompile(`^(shuffle|forgotten|never|deep|lastfm|listenbrainz|played|recent [0-4]|song [0-9]{1,10}|(album|artist) [0-9a-f]{8})$`)

// hasMixtape is whether a Mixtape with the mix verb is on the card, looked at each time, so one
// the App Store installs shows at the page's next load. -sim always has its stand-in.
func (a *app) hasMixtape() bool {
	if a.sim != nil {
		return true
	}
	dir := a.appDir("mixtape")
	if _, err := os.Stat(filepath.Join(dir, "q2-mixtape")); err != nil {
		return false
	}
	b, _ := readSmall(filepath.Join(dir, "q2app"), 4096)
	return slices.Contains(strings.Fields(string(b)), "mix=1")
}

// runMix is the verb's answer to args, niced as Mixtape's own app runs. Its binary runs from a copy
// in tmp, as Deck's and Mixtape's own do, so nothing keeps the card busy and USB storage can always
// take it.
func (a *app) runMix(ctx context.Context, args []string) ([]byte, error) {
	if a.sim != nil {
		return a.sim.Mixtape(a.opts.card, args), nil
	}
	mixOne.Lock()
	defer mixOne.Unlock()
	ctx, cancel := context.WithTimeout(ctx, mixWait)
	defer cancel()
	dir := a.appDir("mixtape")
	b, err := os.ReadFile(filepath.Join(dir, "q2-mixtape"))
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(a.opts.tmp, "q2-deck-mixtape.bin")
	defer os.Remove(bin)
	if err := os.WriteFile(bin, b, 0o755); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, append([]string{"mix"}, args...)...)
	cmd.Env = append(os.Environ(), "Q2_APP_DIR="+dir)
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second // killed, it isn't waited for past this
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
	err = cmd.Wait()
	return out.Bytes(), err
}

// mixes is Mixtape's menu (HEAD: only whether Mixtape is there).
func (w *web) mixes(rw http.ResponseWriter, r *http.Request) {
	if !w.a.hasMixtape() {
		refuse(rw, http.StatusNotFound, "Mixtape isn't on the card")
		return
	}
	if r.Method == http.MethodHead {
		rw.WriteHeader(http.StatusOK)
		return
	}
	w.askMix(rw, r, nil)
}

// mix makes a mix: by its key, or from a song of the library (key song, album or artist with
// track); with op reroll or save and its songs' ids, that mix re-rolled or saved.
func (w *web) mix(rw http.ResponseWriter, r *http.Request) {
	var b struct {
		Key   string   `json:"key"`
		Track string   `json:"track"`
		Op    string   `json:"op"`
		IDs   []uint32 `json:"ids"`
	}
	if !w.a.hasMixtape() {
		refuse(rw, http.StatusNotFound, "Mixtape isn't on the card")
		return
	}
	if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<16)).Decode(&b); err != nil {
		refuse(rw, http.StatusBadRequest, "bad body")
		return
	}
	var args []string
	switch {
	case b.Track != "" && (b.Key == "song" || b.Key == "album" || b.Key == "artist"):
		t, ok := w.a.lib.Index().Track(b.Track)
		if !ok {
			refuse(rw, http.StatusNotFound, "That song isn't in the library")
			return
		}
		args = []string{b.Key, player.Abs(t.Path)}
	case b.Track == "" && mixKey.MatchString(b.Key):
		args = strings.Fields(b.Key)
	default:
		refuse(rw, http.StatusBadRequest, "That isn't one of Mixtape's mixes")
		return
	}
	if b.Op != "" || len(b.IDs) > 0 {
		if (b.Op != "reroll" && b.Op != "save") || args[0] == "recent" || args[0] == "played" || b.Track != "" ||
			len(b.IDs) == 0 || len(b.IDs) > 30 || slices.Contains(b.IDs, 0) {
			refuse(rw, http.StatusBadRequest, "op is reroll or save, with the mix's key and its songs' ids")
			return
		}
		args = append(args, b.Op)
		for _, id := range b.IDs {
			args = append(args, strconv.FormatUint(uint64(id), 10))
		}
	}
	w.askMix(rw, r, args)
	if b.Op == "save" {
		w.a.lib.Rescan() // Deck's Playlists list it
	}
}

// askMix answers the verb's JSON for args, each song with the library's track id (null for one
// Deck hasn't read).
func (w *web) askMix(rw http.ResponseWriter, r *http.Request, args []string) {
	out, err := w.a.runMix(r.Context(), args)
	var m map[string]any
	if err == nil {
		err = json.Unmarshal(out, &m)
	}
	if err != nil {
		refuse(rw, http.StatusBadGateway, "Mixtape didn't answer")
		return
	}
	x := w.a.lib.Index()
	songs, _ := m["songs"].([]any)
	for _, s := range songs {
		if s, ok := s.(map[string]any); ok {
			s["track"] = nil
			p, _ := s["path"].(string)
			if rel, ok := player.Rel(p); ok {
				if t, ok := x.TrackAt(rel); ok {
					s["track"] = t.ID
				}
			}
		}
	}
	reply(rw, http.StatusOK, m)
}
