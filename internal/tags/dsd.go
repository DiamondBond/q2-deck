// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"encoding/binary"
	"fmt"
	"io"
)

// DSD: DSF (a fmt chunk, an ID3v2 tag at the end) and DSDIFF (.dff, big-endian chunks with 64-bit
// sizes, an ID3 chunk as most taggers write it).

// dsdName is a DSD rate as its common name, DSD64 for 2.8224 MHz.
func dsdName(rate int) string {
	if rate > 0 && rate%44100 == 0 {
		return fmt.Sprintf("DSD%d", rate/44100)
	}
	return "DSD"
}

func parseDSF(f io.ReaderAt, r *result) error {
	h := readAt(f, 0, 28)
	if h == nil || string(h[:4]) != "DSD " {
		return ErrUnknown
	}
	if meta := int64(binary.LittleEndian.Uint64(h[20:28])); meta > 0 && meta < r.size {
		parseID3v2(f, meta, r)
	}
	b := readAt(f, 28, 52)
	if b == nil || string(b[:4]) != "fmt " {
		return nil
	}
	r.Channels = int(binary.LittleEndian.Uint32(b[24:28]))
	r.SampleRate = int(binary.LittleEndian.Uint32(b[28:32]))
	r.Bits = 1
	r.Codec = dsdName(r.SampleRate)
	r.DurationMs = durMs(int64(binary.LittleEndian.Uint64(b[36:44])), int64(r.SampleRate))
	return nil
}

func parseDFF(f io.ReaderAt, r *result) error {
	h := readAt(f, 0, 16)
	if h == nil || string(h[:4]) != "FRM8" || string(h[12:16]) != "DSD " {
		return ErrUnknown
	}
	r.Bits = 1
	r.Codec = "DSD"
	var audio int64
	dffChunks(f, 16, r.size, func(id string, body, n int64) {
		switch id {
		case "PROP":
			if t := readAt(f, body, 4); t == nil || string(t) != "SND " {
				return
			}
			dffChunks(f, body+4, body+n, func(id string, body, n int64) {
				switch id {
				case "FS  ":
					if b := readAt(f, body, 4); b != nil {
						r.SampleRate = int(binary.BigEndian.Uint32(b))
					}
				case "CHNL":
					if b := readAt(f, body, 2); b != nil {
						r.Channels = int(binary.BigEndian.Uint16(b))
					}
				}
			})
		case "DSD ":
			audio = n
		case "ID3 ":
			parseID3v2(f, body, r)
		}
	})
	r.Codec = dsdName(r.SampleRate)
	if r.Channels > 0 {
		r.DurationMs = durMs(audio*8/int64(r.Channels), int64(r.SampleRate))
	}
	return nil
}

// dffChunks is chunks with DSDIFF's 64-bit big-endian sizes.
func dffChunks(f io.ReaderAt, pos, end int64, fn func(id string, body, n int64)) {
	for i := 0; pos+12 <= end && i < 1000; i++ {
		h := readAt(f, pos, 12)
		if h == nil {
			return
		}
		n := int64(binary.BigEndian.Uint64(h[4:]))
		if n < 0 || pos+12+n > end {
			n = end - pos - 12
		}
		fn(string(h[:4]), pos+12, n)
		pos += 12 + n + n&1
	}
}
