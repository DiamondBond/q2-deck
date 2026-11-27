// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// Ogg Vorbis, Opus and FLAC: the first packet says which codec, the second holds the comments, and
// the last page's granule position is the length in samples.

const maxOggPages = 1024 // a comment packet with a picture spans a few hundred at most

// oggPackets reads one logical stream's packets in order, page by page, so a packet of any size
// streams through without being held whole. Read gives the current packet's bytes, then io.EOF at
// its end; next moves to the following packet.
type oggPackets struct {
	f      io.ReaderAt
	pos    int64 // the next page's offset
	serial uint32
	pages  int
	segs   []byte // the current page's lacing values
	si     int    // the next of them
	body   []byte
	off    int  // where the current segment's unread bytes start in body
	cur    int  // and how many there are
	done   bool // the current packet's last segment has been reached
}

var errOgg = errors.New("tags: not an Ogg stream")

// page loads the next page of the stream (pages of other streams interleaved are passed over).
func (o *oggPackets) page() error {
	for {
		if o.pages++; o.pages > maxOggPages {
			return errOgg
		}
		h := readAt(o.f, o.pos, 27)
		if h == nil || string(h[:4]) != "OggS" {
			return errOgg
		}
		serial := binary.LittleEndian.Uint32(h[14:18])
		segs := readAt(o.f, o.pos+27, int(h[26]))
		if segs == nil {
			return errOgg
		}
		n := 0
		for _, s := range segs {
			n += int(s)
		}
		start := o.pos + 27 + int64(len(segs))
		o.pos = start + int64(n)
		if o.pages == 1 {
			o.serial = serial
		} else if serial != o.serial {
			continue
		}
		if o.body = readAt(o.f, start, n); o.body == nil {
			return errOgg
		}
		o.segs, o.si, o.off = segs, 0, 0
		return nil
	}
}

func (o *oggPackets) Read(p []byte) (int, error) {
	for o.cur == 0 {
		if o.done {
			return 0, io.EOF
		}
		if o.si == len(o.segs) {
			if err := o.page(); err != nil {
				return 0, err
			}
			continue
		}
		n := int(o.segs[o.si])
		o.si++
		o.cur = n
		o.done = n < 255
	}
	n := min(len(p), o.cur)
	copy(p, o.body[o.off:o.off+n])
	o.off += n
	o.cur -= n
	return n, nil
}

// next skips the rest of the current packet.
func (o *oggPackets) next() error {
	if _, err := io.Copy(io.Discard, o); err != nil {
		return err
	}
	o.done = false
	return nil
}

func parseOgg(f io.ReaderAt, r *result) error {
	o := &oggPackets{f: f}
	head := make([]byte, 64)
	n, err := io.ReadFull(o, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return ErrUnknown
	}
	head = head[:n]
	var rate, preskip int64
	var magic string
	switch {
	case len(head) >= 30 && string(head[:7]) == "\x01vorbis":
		r.Codec, magic = "Vorbis", "\x03vorbis"
		r.Channels = int(head[11])
		rate = int64(binary.LittleEndian.Uint32(head[12:16]))
		r.SampleRate = int(rate)
	case len(head) >= 19 && string(head[:8]) == "OpusHead":
		r.Codec, magic = "Opus", "OpusTags"
		r.Channels = int(head[9])
		preskip = int64(binary.LittleEndian.Uint16(head[10:12]))
		rate, r.SampleRate = 48000, 48000 // Opus always decodes at 48 kHz, its granule's rate
	case len(head) >= 51 && string(head[:5]) == "\x7fFLAC" && string(head[9:13]) == "fLaC":
		si := head[17:]
		r.Codec = "FLAC"
		r.SampleRate = int(si[10])<<12 | int(si[11])<<4 | int(si[12]>>4)
		r.Channels = int(si[12]>>1&7) + 1
		r.Bits = int(si[12]&1)<<4 | int(si[13]>>4) + 1
		rate = int64(r.SampleRate)
	default:
		return ErrUnknown
	}
	if o.next() == nil {
		if magic == "" { // Ogg FLAC: the comment block's 4-byte header
			magic = "\x00\x00\x00\x00"
		}
		m := make([]byte, len(magic))
		if _, err := io.ReadFull(o, m); err == nil && (string(m) == magic || r.Codec == "FLAC" && m[0]&0x7f == 4) {
			r.readComments(o)
		}
	}
	if g := lastGranule(f, r.size, o.serial); g > preskip {
		r.DurationMs = durMs(g-preskip, rate)
	}
	return nil
}

// lastGranule is the granule position of the stream's last page, found in the file's last 64 KB.
func lastGranule(f io.ReaderAt, size int64, serial uint32) int64 {
	n := min(size, 64<<10)
	tail := readAt(f, size-n, int(n))
	for end := len(tail); end > 0; {
		i := bytes.LastIndex(tail[:end], []byte("OggS"))
		if i < 0 || i+27 > len(tail) {
			if i < 0 {
				break
			}
			end = i
			continue
		}
		if binary.LittleEndian.Uint32(tail[i+14:i+18]) == serial {
			if g := int64(binary.LittleEndian.Uint64(tail[i+6 : i+14])); g >= 0 {
				return g
			}
		}
		end = i
	}
	return 0
}
