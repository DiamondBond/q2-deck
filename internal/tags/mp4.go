// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"encoding/binary"
	"io"
	"strings"
)

// MP4 (M4A: AAC, ALAC): boxes walked by offset, so a moov after the audio costs one seek; the length
// from the sound track's mdhd, the codec from its stsd, the tags from udta/meta/ilst.

// boxes calls fn for each box between start and end: its type, where its body starts and where it ends.
// fn returning false stops the walk.
func boxes(f io.ReaderAt, start, end int64, fn func(typ string, body, end int64) bool) {
	for pos, n := start, 0; pos+8 <= end && n < 10000; n++ {
		h := readAt(f, pos, 8)
		if h == nil {
			return
		}
		size, typ, body := int64(binary.BigEndian.Uint32(h[:4])), string(h[4:8]), pos+8
		switch size {
		case 0:
			size = end - pos
		case 1:
			x := readAt(f, pos+8, 8)
			if x == nil {
				return
			}
			size, body = int64(binary.BigEndian.Uint64(x)), pos+16
		}
		if size < body-pos || pos+size > end {
			return
		}
		if !fn(typ, body, pos+size) {
			return
		}
		pos += size
	}
}

var mp4Fields = map[string]field{
	"\xa9nam": fTitle, "\xa9ART": fArtist, "\xa9alb": fAlbum, "aART": fAlbumArtist,
	"\xa9gen": fGenre, "\xa9day": fYear, "\xa9lyr": fLyrics,
}

func parseMP4(f io.ReaderAt, r *result) error {
	var mdat int64
	var mvhd int
	found := false
	boxes(f, 0, r.size, func(typ string, body, end int64) bool {
		switch typ {
		case "ftyp":
			found = true
		case "moov":
			found = true
			mvhd = r.mp4Moov(f, body, end)
		case "mdat":
			mdat += end - body
		}
		return true
	})
	if !found {
		return ErrUnknown
	}
	if r.DurationMs == 0 {
		r.DurationMs = mvhd
	}
	if mdat > 0 && r.DurationMs > 0 {
		r.Kbps = int(mdat * 8 / int64(r.DurationMs))
	}
	return nil
}

// mp4Moov reads moov's tracks and tags; it is mvhd's length in ms, for a file whose tracks don't say.
func (r *result) mp4Moov(f io.ReaderAt, start, end int64) (mvhd int) {
	boxes(f, start, end, func(typ string, body, end int64) bool {
		switch typ {
		case "mvhd":
			mvhd = mdhdMs(f, body)
		case "trak":
			r.mp4Track(f, body, end)
		case "udta":
			boxes(f, body, end, func(typ string, body, end int64) bool {
				if typ == "meta" {
					r.mp4Meta(f, body, end)
				}
				return true
			})
		case "meta":
			r.mp4Meta(f, body, end)
		}
		return true
	})
	return mvhd
}

// mdhdMs reads an mvhd's or mdhd's timescale and duration (their layouts agree) as ms.
func mdhdMs(f io.ReaderAt, body int64) int {
	b := readAt(f, body, 32)
	if b == nil {
		return 0
	}
	if b[0] == 1 {
		return durMs(int64(binary.BigEndian.Uint64(b[24:32])), int64(binary.BigEndian.Uint32(b[20:24])))
	}
	return durMs(int64(binary.BigEndian.Uint32(b[16:20])), int64(binary.BigEndian.Uint32(b[12:16])))
}

// mp4Track reads a trak's mdia: its length and codec when it is the first sound track.
func (r *result) mp4Track(f io.ReaderAt, start, end int64) {
	if r.Codec != "" {
		return
	}
	boxes(f, start, end, func(typ string, body, end int64) bool {
		if typ != "mdia" {
			return true
		}
		var ms int
		sound := false
		var stbl [2]int64
		boxes(f, body, end, func(typ string, body, end int64) bool {
			switch typ {
			case "mdhd":
				ms = mdhdMs(f, body)
			case "hdlr":
				h := readAt(f, body+8, 4)
				sound = h != nil && string(h) == "soun"
			case "minf":
				boxes(f, body, end, func(typ string, body, end int64) bool {
					if typ == "stbl" {
						stbl = [2]int64{body, end}
					}
					return true
				})
			}
			return true
		})
		if sound {
			r.DurationMs = ms
			boxes(f, stbl[0], stbl[1], func(typ string, body, end int64) bool {
				if typ == "stsd" {
					r.mp4SampleEntry(f, body+8, end) // past the version, flags and entry count
				}
				return true
			})
		}
		return false
	})
}

var mp4Codecs = map[string]string{"mp4a": "AAC", "alac": "ALAC", "fLaC": "FLAC", "Opus": "Opus",
	"ac-3": "AC-3", "ec-3": "E-AC-3", ".mp3": "MP3"}

// mp4SampleEntry reads the first sound sample entry: its format, channels, sample size and rate, and
// for ALAC the bit depth and rate its own box gives.
func (r *result) mp4SampleEntry(f io.ReaderAt, pos, end int64) {
	boxes(f, pos, end, func(typ string, body, end int64) bool {
		r.Codec = mp4Codecs[typ]
		if r.Codec == "" {
			r.Codec = strings.TrimSpace(typ)
		}
		b := readAt(f, body, 28)
		if b == nil {
			return false
		}
		version := binary.BigEndian.Uint16(b[8:10])
		r.Channels = int(binary.BigEndian.Uint16(b[16:18]))
		bits := int(binary.BigEndian.Uint16(b[18:20]))
		r.SampleRate = int(binary.BigEndian.Uint32(b[24:28]) >> 16)
		if r.Codec != "AAC" && r.Codec != "Opus" && r.Codec != "MP3" && r.Codec != "AC-3" && r.Codec != "E-AC-3" {
			r.Bits = bits
		}
		children := body + 28
		if version == 1 {
			children += 16
		}
		boxes(f, children, end, func(typ string, body, end int64) bool {
			if typ == "alac" {
				if a := readAt(f, body+4, 24); a != nil {
					r.Bits = int(a[5])
					r.Channels = int(a[9])
					r.SampleRate = int(binary.BigEndian.Uint32(a[20:24]))
				}
			}
			return true
		})
		return false
	})
}

// mp4Meta reads a meta box's ilst. meta is a full box (version and flags first) in MP4, a plain one
// in QuickTime files; the first child's type tells which.
func (r *result) mp4Meta(f io.ReaderAt, start, end int64) {
	if h := readAt(f, start+4, 4); h != nil && string(h) != "hdlr" {
		start += 4
	}
	boxes(f, start, end, func(typ string, body, end int64) bool {
		if typ == "ilst" {
			boxes(f, body, end, func(item string, body, end int64) bool {
				r.mp4Item(f, item, body, end)
				return true
			})
		}
		return true
	})
}

// mp4Item reads one ilst item's first data box.
func (r *result) mp4Item(f io.ReaderAt, item string, start, end int64) {
	fl, text := mp4Fields[item]
	if !text && item != "trkn" && item != "disk" && item != "gnre" && item != "covr" {
		return
	}
	if item == "covr" && r.want&wantPicture == 0 {
		r.HasArt = true
		return
	}
	if fl == fLyrics && r.want&wantLyrics == 0 {
		return
	}
	boxes(f, start, end, func(typ string, body, end int64) bool {
		if typ != "data" || end-body < 8 {
			return true
		}
		n := end - body - 8
		if n > maxPicture || item != "covr" && n > maxText {
			return false
		}
		kind := readAt(f, body, 4)
		data := readAt(f, body+8, int(n))
		if kind == nil || data == nil {
			return false
		}
		switch item {
		case "trkn", "disk":
			if len(data) >= 4 {
				v := int(binary.BigEndian.Uint16(data[2:4]))
				if item == "trkn" && r.Track == 0 {
					r.Track = v
				} else if item == "disk" && r.Disc == 0 {
					r.Disc = v
				}
			}
		case "gnre":
			if len(data) >= 2 {
				if g := int(binary.BigEndian.Uint16(data)) - 1; g >= 0 && g < len(genres) {
					r.set(fGenre, genres[g])
				}
			}
		case "covr":
			mime := "image/jpeg"
			if kind[3] == 14 {
				mime = "image/png"
			}
			r.picture(3, mime, func() []byte { return data })
		default:
			r.set(fl, utf8Text(data))
		}
		return false
	})
}
