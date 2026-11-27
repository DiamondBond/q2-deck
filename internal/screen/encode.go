// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package screen

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"io"
	"time"
)

// Frame kinds and flags (docs/api.md).
const (
	KindKey       = 1
	KindRect      = 2
	KindOff       = 3
	KindKeepAlive = 4

	FlagDeflate = 1

	HeaderSize = 20
	tile       = 16
	tilesX     = (W + tile - 1) / tile
	tilesY     = (H + tile - 1) / tile
	keyEvery   = 10 * time.Second
)

// Level is the deflate level frames are compressed at. Measured under qemu-mipsel on Q2 Pod's
// screenshots, BestSpeed beats HuffmanOnly on both counts for a UI's flat colours: a key frame in
// 10.6 ms and 19 KB against 11.6 ms and 76 KB, a progress bar's band in 0.7 ms and 160 B against
// 0.8 ms and 2.3 KB (its matches leave less for Huffman coding to do).
var Level = flate.BestSpeed

// Rect is a part of the screen.
type Rect struct{ X, Y, W, H int }

// Encoder turns frames into the stream one page gets: a key frame first and every keyEvery, then
// the rectangles that changed since what it sent last. What a page got is what the next frame is
// compared with, so a frame not sent (the page slow to read) is never lost: the next covers it.
type Encoder struct {
	sent    []uint16
	have    bool // sent holds what the page shows
	off     bool // the page was told the screen is off
	lastKey time.Time

	raw bytes.Buffer
	out bytes.Buffer
	zw  *flate.Writer
}

func NewEncoder() *Encoder {
	zw, _ := flate.NewWriter(io.Discard, Level)
	return &Encoder{sent: make([]uint16, W*H), zw: zw}
}

// Encode writes to w what the page needs to show cur (on false: the screen off) at now, and
// reports whether it wrote anything.
func (e *Encoder) Encode(w io.Writer, cur []uint16, on bool, now time.Time) (bool, error) {
	if !on {
		if e.off {
			return false, nil
		}
		e.off, e.have = true, false
		return true, writeHeader(w, KindOff, 0, Rect{}, 0)
	}
	e.off = false
	if !e.have || now.Sub(e.lastKey) >= keyEvery {
		copy(e.sent, cur)
		e.have, e.lastKey = true, now
		return true, e.writeRect(w, KindKey, cur, Rect{0, 0, W, H})
	}
	rects := Changed(e.sent, cur)
	for _, r := range rects {
		for y := r.Y; y < r.Y+r.H; y++ {
			copy(e.sent[y*W+r.X:y*W+r.X+r.W], cur[y*W+r.X:y*W+r.X+r.W])
		}
		if err := e.writeRect(w, KindRect, cur, r); err != nil {
			e.have = false // the page's copy is unknown now: a key frame next
			return true, err
		}
	}
	return len(rects) > 0, nil
}

// writeRect writes r of cur as one frame, its RGB565 pixels little-endian, compressed.
func (e *Encoder) writeRect(w io.Writer, kind byte, cur []uint16, r Rect) error {
	e.raw.Reset()
	e.raw.Grow(r.W * r.H * 2)
	var px [2]byte
	for y := r.Y; y < r.Y+r.H; y++ {
		for _, p := range cur[y*W+r.X : y*W+r.X+r.W] {
			binary.LittleEndian.PutUint16(px[:], p)
			e.raw.Write(px[:])
		}
	}
	e.out.Reset()
	e.zw.Reset(&e.out)
	e.zw.Write(e.raw.Bytes())
	e.zw.Close()
	if err := writeHeader(w, kind, FlagDeflate, r, e.out.Len()); err != nil {
		return err
	}
	_, err := w.Write(e.out.Bytes())
	return err
}

// writeHeader writes a frame's 20 bytes: "Q2SC", kind, flags, 0, x, y, w, h, the payload's length.
func writeHeader(w io.Writer, kind, flags byte, r Rect, n int) error {
	var h [HeaderSize]byte
	copy(h[:4], "Q2SC")
	h[4], h[5] = kind, flags
	binary.LittleEndian.PutUint16(h[8:], uint16(r.X))
	binary.LittleEndian.PutUint16(h[10:], uint16(r.Y))
	binary.LittleEndian.PutUint16(h[12:], uint16(r.W))
	binary.LittleEndian.PutUint16(h[14:], uint16(r.H))
	binary.LittleEndian.PutUint32(h[16:], uint32(n))
	_, err := w.Write(h[:])
	return err
}

// KeepAlive writes a frame with nothing in it, so the connection is seen to be alive.
func KeepAlive(w io.Writer) error { return writeHeader(w, KindKeepAlive, 0, Rect{}, 0) }

// Changed is where cur differs from old: tiles of 16 px compared, then each band of changed tile
// rows (bands two clear tile rows apart are kept apart) as its bounding rectangle.
func Changed(old, cur []uint16) []Rect {
	var rects []Rect
	band := Rect{}
	inBand, gap := false, 0
	flush := func() {
		if inBand {
			rects = append(rects, band)
		}
		inBand = false
	}
	for ty := 0; ty < tilesY; ty++ {
		y0, y1 := ty*tile, min(ty*tile+tile, H)
		minX, maxX := W, -1
		for tx := 0; tx < tilesX; tx++ {
			x0, x1 := tx*tile, min(tx*tile+tile, W)
			if tileDiffers(old, cur, x0, x1, y0, y1) {
				minX, maxX = min(minX, x0), max(maxX, x1)
			}
		}
		if maxX < 0 {
			if gap++; gap >= 2 {
				flush()
			}
			continue
		}
		gap = 0
		if !inBand {
			band, inBand = Rect{minX, y0, maxX - minX, y1 - y0}, true
			continue
		}
		x0, x1 := min(band.X, minX), max(band.X+band.W, maxX)
		band = Rect{x0, band.Y, x1 - x0, y1 - band.Y}
	}
	flush()
	return rects
}

func tileDiffers(old, cur []uint16, x0, x1, y0, y1 int) bool {
	for y := y0; y < y1; y++ {
		a, b := old[y*W+x0:y*W+x1], cur[y*W+x0:y*W+x1]
		for i := range a {
			if a[i] != b[i] {
				return true
			}
		}
	}
	return false
}

// RGB565 packs 8-bit red, green and blue.
func RGB565(r, g, b uint8) uint16 {
	return uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(b>>3)
}
