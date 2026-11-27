// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package live keeps a versioned state of top-level JSON values for many watchers: a change bumps
// the version once, and a watcher asks for what changed since the version it last saw, so a slow
// one gets one patch for many changes, and one reconnecting gets the keys changed since its last
// event, or the whole state.
package live

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"slices"
	"sync"
)

// Hub is the state.
type Hub struct {
	mu      sync.Mutex
	base    uint64 // this run's first version
	v       uint64
	vals    map[string]json.RawMessage
	at      map[string]uint64 // the version each key last changed at
	order   []string          // keys in the order first set, as the state lists them
	waiters map[chan struct{}]bool
	extra   map[string]json.RawMessage // side values (the library's progress), not versioned
	extraV  uint64
}

// New is an empty hub whose state lists keys in that order (others after them, as first set). Its
// versions start at a random number, so an id kept from an earlier run of the app is never taken for
// one of this run's.
func New(keys ...string) *Hub {
	var b [8]byte
	rand.Read(b[:])
	base := binary.LittleEndian.Uint64(b[:])>>24 | 1<<32 // 2^32 to 2^41: safe in JavaScript
	return &Hub{base: base, v: base, vals: map[string]json.RawMessage{}, at: map[string]uint64{},
		order: keys, waiters: map[chan struct{}]bool{}, extra: map[string]json.RawMessage{}}
}

// Set stores vals' values; any that differ from what is stored bump the version, once. It reports
// the version after.
func (h *Hub) Set(vals map[string]any) uint64 {
	enc := make(map[string]json.RawMessage, len(vals))
	for k, v := range vals {
		b, err := json.Marshal(v)
		if err != nil {
			continue
		}
		enc[k] = b
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	bumped := false
	for k, b := range enc {
		old, ok := h.vals[k]
		if ok && string(old) == string(b) {
			continue
		}
		if !bumped {
			h.v++
			bumped = true
		}
		if !ok && !slices.Contains(h.order, k) {
			h.order = append(h.order, k)
		}
		h.vals[k], h.at[k] = b, h.v
	}
	if bumped {
		h.wakeLocked()
	}
	return h.v
}

// SetExtra stores a side value (an event of its own kind) and wakes the watchers.
func (h *Hub) SetExtra(kind string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if string(h.extra[kind]) == string(b) {
		return
	}
	h.extra[kind] = b
	h.extraV++
	h.wakeLocked()
}

func (h *Hub) wakeLocked() {
	for w := range h.waiters {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

// Version is the current version.
func (h *Hub) Version() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.v
}

// Since is what changed after version v: the keys and their values now, and the version they make.
// full is true, and every key given, when v isn't one of this run's (0, an earlier run's, a later
// one).
func (h *Hub) Since(v uint64) (vals map[string]json.RawMessage, keys []string, now uint64, full bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	full = v < h.base || v > h.v
	vals = map[string]json.RawMessage{}
	for _, k := range h.order {
		if _, ok := h.vals[k]; ok && (full || h.at[k] > v) {
			vals[k] = h.vals[k]
			keys = append(keys, k)
		}
	}
	return vals, keys, h.v, full
}

// Extra is the side values and a counter that moves when any changes.
func (h *Hub) Extra() (map[string]json.RawMessage, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]json.RawMessage, len(h.extra))
	for k, v := range h.extra {
		out[k] = v
	}
	return out, h.extraV
}

// Watch is a channel that gets a value (dropped when one waits already) at each change, and the
// function that stops it.
func (h *Hub) Watch() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.waiters[ch] = true
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.waiters, ch)
		h.mu.Unlock()
	}
}

// Watchers is how many are watching.
func (h *Hub) Watchers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.waiters)
}
