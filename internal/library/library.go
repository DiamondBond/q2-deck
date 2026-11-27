// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package library is the card's music: its songs read with internal/tags, grouped into albums and
// artists, its folders and playlists. A scan runs in the background at low priority and reads only
// the songs that changed since the cache; the index it builds replaces the one served when it ends,
// so the last scan's index serves from the start.
package library

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DiamondBond/q2-deck/internal/tags"
)

// The library's states, as /api/info names them.
const (
	Scanning = "scanning"
	Ready    = "ready"
	None     = "none" // no card
)

// Progress is a scan's: songs read of those found.
type Progress struct {
	State   string `json:"state"`
	Scanned int    `json:"scanned"`
	Total   int    `json:"total"`
}

// Library scans the card at Root and keeps the index.
type Library struct {
	root  string
	cache string // the cache file, in the app's folder on the card
	// notify is called from the scan when Progress or the index changes, at most every notifyEvery
	// while a scan counts.
	notify func()

	idx   atomic.Pointer[Index]
	again chan struct{}

	mu       sync.Mutex
	prog     Progress
	notified time.Time
}

const notifyEvery = 500 * time.Millisecond

// New is a library of the card at root that caches in cacheFile; Run scans it.
func New(root, cacheFile string, notify func()) *Library {
	l := &Library{root: root, cache: cacheFile, notify: notify, again: make(chan struct{}, 1),
		prog: Progress{State: Scanning}}
	l.idx.Store(build(nil, nil, nil))
	return l
}

// Index is the library as last built; it never changes.
func (l *Library) Index() *Index { return l.idx.Load() }

func (l *Library) Progress() Progress {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.prog
}

// Rescan asks for another scan once the one running, if any, ends.
func (l *Library) Rescan() {
	select {
	case l.again <- struct{}{}:
	default:
	}
}

// Run serves the cache's index, then scans, and scans again at each Rescan, until stop closes.
func (l *Library) Run(stop <-chan struct{}) {
	snap, err := readCache(l.cache)
	if err == nil {
		l.idx.Store(build(snap.entries, snap.covers, snap.playlists))
		l.notify()
	}
	for {
		done := make(chan struct{})
		go func() {
			defer close(done)
			lowerPriority()
			snap = l.scan(snap, stop)
		}()
		<-done
		select {
		case <-stop:
			return
		case <-l.again:
		}
	}
}

func (l *Library) setProgress(p Progress, force bool) {
	l.mu.Lock()
	changed := p.State != l.prog.State
	l.prog = p
	due := force || changed || time.Since(l.notified) >= notifyEvery
	if due {
		l.notified = time.Now()
	}
	l.mu.Unlock()
	if due {
		l.notify()
	}
}

// scan walks the card, reads the songs not in last (or changed since), and swaps in the index built:
// the snapshot it was built from is the next scan's last. A card that isn't there (its app folder
// gone, as under USB storage) keeps the index as it is.
func (l *Library) scan(last snapshot, stop <-chan struct{}) snapshot {
	stopped := func() bool {
		select {
		case <-stop:
			return true
		default:
			return false
		}
	}
	if !l.present() {
		l.setProgress(Progress{State: None}, true)
		return last
	}
	l.setProgress(Progress{State: Scanning}, true)
	w, err := walk(l.root, stopped)
	if err != nil || stopped() || !l.present() {
		l.setProgress(Progress{State: None}, true)
		return last
	}
	known := make(map[string]entry, len(last.entries))
	for _, e := range last.entries {
		known[e.rel] = e
	}
	changed := len(w.audio) != len(last.entries)
	next := snapshot{entries: make([]entry, 0, len(w.audio)), covers: w.covers}
	for i, f := range w.audio {
		if stopped() {
			return last
		}
		e, ok := known[f.rel]
		if !ok || e.size != f.size || e.mtime != f.mtime {
			info, _ := tags.Read(filepath.Join(l.root, filepath.FromSlash(f.rel)))
			e, changed = entry{file: f, Info: info}, true
		}
		next.entries = append(next.entries, e)
		l.setProgress(Progress{State: Scanning, Scanned: i + 1, Total: len(w.audio)}, false)
	}
	next.playlists = readPlaylistFiles(l.root, w.playlists)
	idx := build(next.entries, next.covers, next.playlists)
	l.idx.Store(idx)
	if (changed || !sameExtras(next, last)) && l.present() {
		writeCache(l.cache, next) // without it the next start reads every song again, no worse
	}
	n := len(idx.Tracks)
	l.setProgress(Progress{State: Ready, Scanned: n, Total: n}, true)
	return next
}

// present is whether the card is there: the app's folder, where the cache goes, is on it.
func (l *Library) present() bool {
	_, err := os.Stat(filepath.Dir(l.cache))
	return err == nil
}

// sameExtras is whether a and b have the same folder pictures and playlists.
func sameExtras(a, b snapshot) bool {
	if len(a.covers) != len(b.covers) || len(a.playlists) != len(b.playlists) {
		return false
	}
	for k, v := range a.covers {
		if b.covers[k] != v {
			return false
		}
	}
	for i := range a.playlists {
		if a.playlists[i] != b.playlists[i] {
			return false
		}
	}
	return true
}
