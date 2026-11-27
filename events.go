// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

const keepAlive = 15 * time.Second

// events is the live state as Server-Sent Events (docs/api.md): a full state, then patches of the
// keys that changed, each with the version as its id; a Last-Event-ID resumes from it. The
// library's progress comes as library events.
func (w *web) events(rw http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(rw)
	h := rw.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	rw.WriteHeader(http.StatusOK)
	w.a.stream(1)
	defer w.a.stream(-1)
	wake, stop := w.a.hub.Watch()
	defer stop()

	last, _ := strconv.ParseUint(r.Header.Get("Last-Event-ID"), 10, 64)
	extraSeen := ^uint64(0)
	ticker := time.NewTicker(keepAlive)
	defer ticker.Stop()
	var buf bytes.Buffer
	for {
		buf.Reset()
		last = w.stateEvent(&buf, last)
		if extra, v := w.a.hub.Extra(); v != extraSeen {
			extraSeen = v
			if lib, ok := extra["library"]; ok {
				buf.WriteString("event: library\ndata: ")
				buf.Write(lib)
				buf.WriteString("\n\n")
			}
		}
		if buf.Len() > 0 {
			rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, err := rw.Write(buf.Bytes()); err != nil || rc.Flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-w.a.quit:
			return
		case <-wake:
		case <-ticker.C:
			rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, err := io.WriteString(rw, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

// stateEvent writes to buf what changed since version last, as a state or a patch event, and is the
// version it brings the page to. The playback's position is taken at this moment.
func (w *web) stateEvent(buf *bytes.Buffer, last uint64) uint64 {
	vals, keys, v, full := w.a.hub.Since(last)
	if len(keys) == 0 {
		return last
	}
	kind := "patch"
	if full {
		kind = "state"
	}
	buf.WriteString("event: " + kind + "\nid: " + strconv.FormatUint(v, 10) + "\ndata: {\"v\":" +
		strconv.FormatUint(v, 10))
	for _, k := range keys {
		val := vals[k]
		if k == "playback" {
			val, _ = json.Marshal(w.a.playbackNow())
		}
		buf.WriteString(",\"" + k + "\":")
		buf.Write(val)
	}
	buf.WriteString("}\n\n")
	return v
}

// writeGunzipped writes gz's content unpacked, for a client that doesn't take gzip.
func writeGunzipped(rw http.ResponseWriter, gz []byte) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		refuse(rw, http.StatusInternalServerError, "The library couldn't be read")
		return
	}
	io.Copy(rw, zr)
}
