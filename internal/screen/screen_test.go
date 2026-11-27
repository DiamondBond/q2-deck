// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package screen

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"
)

// frame is one frame of the stream, as the page reads it.
type frame struct {
	kind, flags byte
	r           Rect
	payload     []byte
}

func readFrames(t *testing.T, b []byte) []frame {
	t.Helper()
	var out []frame
	for len(b) > 0 {
		if len(b) < HeaderSize || string(b[:4]) != "Q2SC" {
			t.Fatalf("bad header %x", b[:min(len(b), HeaderSize)])
		}
		f := frame{kind: b[4], flags: b[5], r: Rect{int(binary.LittleEndian.Uint16(b[8:])),
			int(binary.LittleEndian.Uint16(b[10:])), int(binary.LittleEndian.Uint16(b[12:])),
			int(binary.LittleEndian.Uint16(b[14:]))}}
		n := int(binary.LittleEndian.Uint32(b[16:]))
		f.payload, b = b[HeaderSize:HeaderSize+n], b[HeaderSize+n:]
		out = append(out, f)
	}
	return out
}

// apply draws f into page as the page does.
func apply(t *testing.T, page []uint16, f frame) {
	t.Helper()
	px, err := io.ReadAll(flate.NewReader(bytes.NewReader(f.payload)))
	if err != nil || len(px) != f.r.W*f.r.H*2 || f.flags != FlagDeflate {
		t.Fatalf("payload: %v %d for %+v", err, len(px), f.r)
	}
	for y := 0; y < f.r.H; y++ {
		for x := 0; x < f.r.W; x++ {
			page[(f.r.Y+y)*W+f.r.X+x] = binary.LittleEndian.Uint16(px[(y*f.r.W+x)*2:])
		}
	}
}

func paint(img []uint16, r Rect, c uint16) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			img[y*W+x] = c
		}
	}
}

func TestChanged(t *testing.T) {
	old, cur := make([]uint16, W*H), make([]uint16, W*H)
	if r := Changed(old, cur); len(r) != 0 {
		t.Fatal(r)
	}
	paint(cur, Rect{20, 20, 5, 5}, 1)    // tiles (1,1)
	paint(cur, Rect{100, 40, 30, 2}, 2)  // tiles (6..8, 2): one tile row on, so the same band
	paint(cur, Rect{370, 300, 5, 20}, 3) // far below: a band of its own
	want := []Rect{{16, 16, 128, 32}, {368, 288, 7, 32}}
	if r := Changed(old, cur); !reflect.DeepEqual(r, want) {
		t.Fatalf("%+v", r)
	}
}

func TestEncoder(t *testing.T) {
	e := NewEncoder()
	cur, page := make([]uint16, W*H), make([]uint16, W*H)
	paint(cur, Rect{0, 0, W, H}, RGB565(255, 255, 255))
	now := time.Now()
	var b bytes.Buffer
	if wrote, err := e.Encode(&b, cur, true, now); !wrote || err != nil {
		t.Fatal(wrote, err)
	}
	fs := readFrames(t, b.Bytes())
	if len(fs) != 1 || fs[0].kind != KindKey || fs[0].r != (Rect{0, 0, W, H}) {
		t.Fatalf("%+v", fs)
	}
	apply(t, page, fs[0])

	// Nothing changed: nothing sent.
	b.Reset()
	if wrote, _ := e.Encode(&b, cur, true, now.Add(time.Second)); wrote || b.Len() != 0 {
		t.Fatal("sent with no change")
	}
	// Two changes: their rectangles, and the page shows the frame.
	paint(cur, Rect{10, 30, 50, 20}, RGB565(0, 0, 255))
	paint(cur, Rect{200, 250, 10, 10}, 7)
	b.Reset()
	e.Encode(&b, cur, true, now.Add(2*time.Second))
	fs = readFrames(t, b.Bytes())
	if len(fs) != 2 || fs[0].kind != KindRect {
		t.Fatalf("%+v", fs)
	}
	for _, f := range fs {
		apply(t, page, f)
	}
	if !reflect.DeepEqual(page, cur) {
		t.Fatal("the page doesn't show the frame")
	}
	// Off once, then a key frame when it's back; and a key frame every keyEvery.
	b.Reset()
	e.Encode(&b, cur, false, now.Add(3*time.Second))
	e.Encode(&b, cur, false, now.Add(4*time.Second))
	e.Encode(&b, cur, true, now.Add(5*time.Second))
	fs = readFrames(t, b.Bytes())
	if len(fs) != 2 || fs[0].kind != KindOff || len(fs[0].payload) != 0 || fs[1].kind != KindKey {
		t.Fatalf("%+v", fs)
	}
	paint(cur, Rect{0, 0, 1, 1}, 9)
	b.Reset()
	e.Encode(&b, cur, true, now.Add(5*time.Second+keyEvery))
	if fs = readFrames(t, b.Bytes()); len(fs) != 1 || fs[0].kind != KindKey {
		t.Fatalf("%+v", fs)
	}
	b.Reset()
	KeepAlive(&b)
	if fs = readFrames(t, b.Bytes()); fs[0].kind != KindKeepAlive || len(fs[0].payload) != 0 {
		t.Fatal("keep-alive")
	}
}

// A write that fails leaves the page's copy unknown: the next frame is a key frame.
func TestEncoderFailedWrite(t *testing.T) {
	e := NewEncoder()
	cur := make([]uint16, W*H)
	now := time.Now()
	e.Encode(io.Discard, cur, true, now)
	paint(cur, Rect{0, 0, 10, 10}, 5)
	if _, err := e.Encode(failWriter{}, cur, true, now); err == nil {
		t.Fatal("no error")
	}
	var b bytes.Buffer
	e.Encode(&b, cur, true, now)
	if fs := readFrames(t, b.Bytes()); len(fs) != 1 || fs[0].kind != KindKey {
		t.Fatalf("%+v", fs)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("gone") }

type countSource struct{ grabs, closes int }

func (c *countSource) Grab(dst []uint16) error {
	c.grabs++
	dst[0] = uint16(c.grabs)
	return nil
}
func (c *countSource) Close() error { c.closes++; return nil }

func TestMirror(t *testing.T) {
	src := &countSource{}
	opens, off := 0, false
	m := NewMirror(func() (Source, error) { opens++; return src, nil }, func() bool { return off })
	dst := make([]uint16, W*H)
	if _, err := m.Frame(dst, 0); err == nil {
		t.Fatal("a frame before Join")
	}
	m.Join()
	m.Join()
	on, _ := m.Frame(dst, time.Hour)
	m.Frame(dst, time.Hour) // fresh enough: the same frame
	if !on || src.grabs != 1 || dst[0] != 1 || opens != 1 {
		t.Fatal(on, src.grabs, dst[0], opens)
	}
	m.Frame(dst, 0)
	if src.grabs != 2 {
		t.Fatal(src.grabs)
	}
	off = true // the firmware says the screen is off: nothing read
	if on, _ := m.Frame(dst, 0); on || src.grabs != 2 {
		t.Fatal("grabbed while off")
	}
	m.Leave()
	if src.closes != 0 {
		t.Fatal("closed with a page left")
	}
	m.Leave()
	if src.closes != 1 {
		t.Fatal("not closed")
	}
}
