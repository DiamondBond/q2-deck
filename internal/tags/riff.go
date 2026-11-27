// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"encoding/binary"
	"io"
)

// WAV and AIFF: chunked files, little-endian and big-endian, whose tags are an ID3 chunk or, for
// WAV, a LIST INFO chunk.

// chunks calls fn for each chunk from pos to end: its id, body offset and size. Bodies are padded to
// an even length. be is AIFF's byte order.
func chunks(f io.ReaderAt, pos, end int64, be bool, fn func(id string, body, n int64)) {
	for i := 0; pos+8 <= end && i < 1000; i++ {
		h := readAt(f, pos, 8)
		if h == nil {
			return
		}
		n := int64(binary.LittleEndian.Uint32(h[4:]))
		if be {
			n = int64(binary.BigEndian.Uint32(h[4:]))
		}
		if pos+8+n > end {
			n = end - pos - 8 // a data chunk whose size was never filled in (a cut recording)
		}
		fn(string(h[:4]), pos+8, n)
		pos += 8 + n + n&1
	}
}

var infoFields = map[string]field{"INAM": fTitle, "IART": fArtist, "IPRD": fAlbum, "IGNR": fGenre,
	"ICRD": fYear, "ITRK": fTrack, "IPRT": fTrack}

func parseWAV(f io.ReaderAt, r *result) error {
	h := readAt(f, 0, 12)
	if h == nil || string(h[:4]) != "RIFF" && string(h[:4]) != "RF64" || string(h[8:12]) != "WAVE" {
		return ErrUnknown
	}
	r.Codec = "WAV"
	info := &result{picKind: -1}
	var byteRate int64
	chunks(f, 12, r.size, false, func(id string, body, n int64) {
		switch id {
		case "fmt ":
			if b := readAt(f, body, 16); b != nil {
				r.Channels = int(binary.LittleEndian.Uint16(b[2:4]))
				r.SampleRate = int(binary.LittleEndian.Uint32(b[4:8]))
				byteRate = int64(binary.LittleEndian.Uint32(b[8:12]))
				r.Bits = int(binary.LittleEndian.Uint16(b[14:16]))
			}
		case "data":
			if byteRate > 0 {
				r.DurationMs = int(n * 1000 / byteRate)
			}
		case "id3 ", "ID3 ":
			parseID3v2(f, body, r)
		case "LIST":
			if t := readAt(f, body, 4); t != nil && string(t) == "INFO" {
				chunks(f, body+4, body+n, false, func(id string, body, n int64) {
					if fl, ok := infoFields[id]; ok && n < 4096 {
						if b := readAt(f, body, int(n)); b != nil {
							info.set(fl, utf8Text(bytes.TrimRight(b, "\x00")))
						}
					}
				})
			}
		}
	})
	r.fillFrom(info.Info)
	return nil
}

func parseAIFF(f io.ReaderAt, r *result) error {
	h := readAt(f, 0, 12)
	if h == nil || string(h[:4]) != "FORM" || string(h[8:12]) != "AIFF" && string(h[8:12]) != "AIFC" {
		return ErrUnknown
	}
	r.Codec = "AIFF"
	text := &result{picKind: -1}
	chunks(f, 12, r.size, true, func(id string, body, n int64) {
		switch id {
		case "COMM":
			if b := readAt(f, body, 18); b != nil {
				r.Channels = int(binary.BigEndian.Uint16(b[0:2]))
				frames := int64(binary.BigEndian.Uint32(b[2:6]))
				r.Bits = int(binary.BigEndian.Uint16(b[6:8]))
				r.SampleRate = extended(b[8:18])
				r.DurationMs = durMs(frames, int64(r.SampleRate))
			}
		case "ID3 ", "id3 ":
			parseID3v2(f, body, r)
		case "NAME", "AUTH":
			if b := readAt(f, body, int(min(n, 4096))); b != nil {
				fl := fTitle
				if id == "AUTH" {
					fl = fArtist
				}
				text.set(fl, utf8Text(b))
			}
		}
	})
	r.fillFrom(text.Info) // second to the ID3 chunk, wherever it is
	return nil
}

// extended is an 80-bit IEEE extended float (AIFF's sample rate) as an integer, without floats.
func extended(b []byte) int {
	exp := int(b[0]&0x7f)<<8 | int(b[1])
	mant := binary.BigEndian.Uint64(b[2:10])
	shift := 16383 + 63 - exp
	if shift < 0 || shift > 63 {
		return 0
	}
	return int(mant >> uint(shift))
}
