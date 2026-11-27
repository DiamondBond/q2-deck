// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"encoding/binary"
	"io"
)

// MPEG audio (MP3, MP2) and raw AAC (ADTS): their tags are ID3v2 before the audio, APEv2 and ID3v1
// after it; the length is the Xing/Info or VBRI header's frame count, else the bitrate's estimate.

type mpegFrame struct {
	mpeg1    bool
	layer    int
	kbps     int
	rate     int
	channels int
	size     int // the frame's bytes
	spf      int // samples per frame
	side     int // its side information's bytes (layer III), where Xing follows
}

var mpegKbps = [2][3][16]int{
	{ // MPEG-1: layers I, II, III
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
	},
	{ // MPEG-2 and 2.5
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	},
}

// mpegHeader reads a frame header; false when h isn't one.
func mpegHeader(h []byte) (mpegFrame, bool) {
	if len(h) < 4 || h[0] != 0xFF || h[1]&0xE0 != 0xE0 {
		return mpegFrame{}, false
	}
	ver, layerBits := (h[1]>>3)&3, (h[1]>>1)&3
	br, sr, pad := int(h[2]>>4), int((h[2]>>2)&3), int((h[2]>>1)&1)
	if ver == 1 || layerBits == 0 || br == 0 || br == 15 || sr == 3 {
		return mpegFrame{}, false
	}
	f := mpegFrame{mpeg1: ver == 3, layer: 4 - int(layerBits), channels: 2}
	if h[3]>>6 == 3 {
		f.channels = 1
	}
	vi := 1
	if f.mpeg1 {
		vi = 0
	}
	f.kbps = mpegKbps[vi][f.layer-1][br]
	f.rate = [3]int{44100, 48000, 32000}[sr]
	switch ver {
	case 2:
		f.rate /= 2
	case 0:
		f.rate /= 4
	}
	switch {
	case f.layer == 1:
		f.spf, f.size = 384, (12*f.kbps*1000/f.rate+pad)*4
	case f.layer == 2 || f.mpeg1:
		f.spf, f.size = 1152, 144*f.kbps*1000/f.rate+pad
	default:
		f.spf, f.size = 576, 72*f.kbps*1000/f.rate+pad
	}
	switch {
	case f.mpeg1 && f.channels == 1, !f.mpeg1 && f.channels == 2:
		f.side = 17
	case f.mpeg1:
		f.side = 32
	default:
		f.side = 9
	}
	return f, f.size > 4
}

func parseMPEG(f io.ReaderAt, r *result) error {
	start := int64(0)
	if parseID3v2(f, 0, r) {
		start = skipID3v2(f, 0)
	}
	end := r.trailingTags(f)
	pos, fr, ok := findMPEGFrame(f, start, end)
	if !ok {
		return nil // tags without audio we can read: keep them
	}
	r.SampleRate, r.Channels = fr.rate, fr.channels
	r.Codec = [4]string{"", "MP1", "MP2", "MP3"}[fr.layer]
	frames, bytes := int64(0), end-pos
	if b := readAt(f, pos+4+int64(fr.side), 16); b != nil && fr.layer == 3 &&
		(string(b[:4]) == "Xing" || string(b[:4]) == "Info") {
		flags, at := binary.BigEndian.Uint32(b[4:8]), 8
		if flags&1 != 0 {
			frames, at = int64(binary.BigEndian.Uint32(b[at:at+4])), at+4
		}
		if flags&2 != 0 {
			if n := int64(binary.BigEndian.Uint32(b[at : at+4])); n > 0 && n <= bytes {
				bytes = n
			}
		}
	} else if b := readAt(f, pos+4+32, 18); b != nil && string(b[:4]) == "VBRI" {
		if n := int64(binary.BigEndian.Uint32(b[10:14])); n > 0 && n <= bytes {
			bytes = n
		}
		frames = int64(binary.BigEndian.Uint32(b[14:18]))
	}
	if frames > 0 {
		r.DurationMs = durMs(frames*int64(fr.spf), int64(fr.rate))
		if r.DurationMs > 0 {
			r.Kbps = int(bytes * 8 / int64(r.DurationMs))
		}
	} else {
		r.Kbps = fr.kbps
		r.DurationMs = int(bytes * 8 / int64(fr.kbps))
	}
	return nil
}

// trailingTags reads APEv2 and ID3v1 at the file's end, and is where the audio ends before them.
func (r *result) trailingTags(f io.ReaderAt) int64 {
	end := r.size
	if parseID3v1(f, r.size, r) {
		end -= 128
	}
	if n := parseAPETag(f, end, r); n > 0 {
		end -= n
	}
	return end
}

// findMPEGFrame is the first frame header at or after pos, within 64 KB, that a second header follows.
func findMPEGFrame(f io.ReaderAt, pos, end int64) (int64, mpegFrame, bool) {
	n := int64(64 << 10)
	if pos+n > end {
		n = end - pos
	}
	if n < 4 {
		return 0, mpegFrame{}, false
	}
	buf := readAt(f, pos, int(n))
	if buf == nil {
		return 0, mpegFrame{}, false
	}
	for i := 0; i+4 <= len(buf); i++ {
		if buf[i] != 0xFF {
			continue
		}
		fr, ok := mpegHeader(buf[i:])
		if !ok {
			continue
		}
		next := pos + int64(i) + int64(fr.size)
		if next+4 > end { // the file's only frame
			return pos + int64(i), fr, true
		}
		if h := readAt(f, next, 4); h != nil {
			if g, ok := mpegHeader(h); ok && g.layer == fr.layer && g.rate == fr.rate {
				return pos + int64(i), fr, true
			}
		}
	}
	return 0, mpegFrame{}, false
}

var adtsRates = []int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// parseADTS reads a raw AAC stream: rate and channels from its first frame header, the length from
// the average size of its first 200 frames.
func parseADTS(f io.ReaderAt, r *result) error {
	start := int64(0)
	if parseID3v2(f, 0, r) {
		start = skipID3v2(f, 0)
	}
	end := r.trailingTags(f)
	r.Codec = "AAC"
	pos, frames := start, int64(0)
	for frames < 200 && pos+7 <= end {
		h := readAt(f, pos, 7)
		if h == nil || h[0] != 0xFF || h[1]&0xF6 != 0xF0 {
			break
		}
		sr := int(h[2]>>2) & 15
		length := int64(h[3]&3)<<11 | int64(h[4])<<3 | int64(h[5]>>5)
		if sr >= len(adtsRates) || length < 7 {
			break
		}
		if frames == 0 {
			r.SampleRate = adtsRates[sr]
			r.Channels = int(h[2]&1)<<2 | int(h[3]>>6)
		}
		frames++
		pos += length
	}
	if frames > 0 && pos > start {
		total := (end - start) * frames / (pos - start)
		r.DurationMs = durMs(total*1024, int64(r.SampleRate))
	}
	return nil
}
