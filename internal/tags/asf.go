// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"encoding/binary"
	"io"
	"strconv"
	"strings"
)

// WMA (ASF): the header object's File Properties (length), Stream Properties (format), Content
// Description and Extended Content Description (tags, WM/Picture).

// ASF's object GUIDs, as their bytes are stored.
const (
	asfHeader      = "\x30\x26\xB2\x75\x8E\x66\xCF\x11\xA6\xD9\x00\xAA\x00\x62\xCE\x6C"
	asfFileProps   = "\xA1\xDC\xAB\x8C\x47\xA9\xCF\x11\x8E\xE4\x00\xC0\x0C\x20\x53\x65"
	asfStreamProps = "\x91\x07\xDC\xB7\xB7\xA9\xCF\x11\x8E\xE6\x00\xC0\x0C\x20\x53\x65"
	asfContent     = "\x33\x26\xB2\x75\x8E\x66\xCF\x11\xA6\xD9\x00\xAA\x00\x62\xCE\x6C"
	asfExtContent  = "\x40\xA4\xD0\xD2\x07\xE3\xD2\x11\x97\xF0\x00\xA0\xC9\x5E\xA8\x50"
	asfAudio       = "\x40\x9E\x69\xF8\x4D\x5B\xCF\x11\xA8\xFD\x00\x80\x5F\x5C\x44\x2B"
)

var asfFields = map[string]field{
	"WM/ALBUMTITLE": fAlbum, "WM/ALBUMARTIST": fAlbumArtist, "WM/GENRE": fGenre,
	"WM/TRACKNUMBER": fTrack, "WM/YEAR": fYear, "WM/PARTOFSET": fDisc, "WM/LYRICS": fLyrics,
}

func parseASF(f io.ReaderAt, r *result) error {
	h := readAt(f, 0, 30)
	if h == nil || string(h[:16]) != asfHeader {
		return ErrUnknown
	}
	r.Codec = "WMA"
	end := min(int64(binary.LittleEndian.Uint64(h[16:24])), r.size)
	for pos, i := int64(30), 0; pos+24 <= end && i < 1000; i++ {
		oh := readAt(f, pos, 24)
		if oh == nil {
			break
		}
		n := int64(binary.LittleEndian.Uint64(oh[16:24]))
		if n < 24 || pos+n > end {
			break
		}
		if n <= maxPicture {
			r.asfObject(f, string(oh[:16]), pos+24, n-24)
		}
		pos += n
	}
	return nil
}

func (r *result) asfObject(f io.ReaderAt, guid string, body, n int64) {
	switch guid {
	case asfFileProps:
		if b := readAt(f, body, 64); b != nil {
			play := int64(binary.LittleEndian.Uint64(b[40:48])) / 10000 // 100 ns units
			preroll := int64(binary.LittleEndian.Uint64(b[56:64]))
			if play > preroll {
				r.DurationMs = int(play - preroll)
			}
		}
	case asfStreamProps:
		if b := readAt(f, body, 70); b != nil && string(b[:16]) == asfAudio {
			w := b[54:]
			r.Channels = int(binary.LittleEndian.Uint16(w[2:4]))
			r.SampleRate = int(binary.LittleEndian.Uint32(w[4:8]))
			r.Kbps = int(binary.LittleEndian.Uint32(w[8:12])) * 8 / 1000
			if binary.LittleEndian.Uint16(w[0:2]) == 0x0163 { // WMA Lossless
				r.Bits = int(binary.LittleEndian.Uint16(w[14:16]))
			}
		}
	case asfContent:
		b := readAt(f, body, int(n))
		if len(b) < 10 {
			return
		}
		at := 10
		for i, fl := range []field{fTitle, fArtist} {
			l := int(binary.LittleEndian.Uint16(b[2*i:]))
			if at+l > len(b) {
				return
			}
			r.set(fl, utf16Text(b[at:at+l], false))
			at += l
		}
	case asfExtContent:
		b := readAt(f, body, int(n))
		if len(b) < 2 {
			return
		}
		count, b := int(binary.LittleEndian.Uint16(b)), b[2:]
		for i := 0; i < count && len(b) >= 2; i++ {
			nl := int(binary.LittleEndian.Uint16(b))
			if 2+nl+4 > len(b) {
				return
			}
			name := strings.ToUpper(strings.TrimRight(utf16Text(b[2:2+nl], false), "\x00"))
			typ := binary.LittleEndian.Uint16(b[2+nl:])
			vl := int(binary.LittleEndian.Uint16(b[4+nl:]))
			if 6+nl+vl > len(b) {
				return
			}
			v := b[6+nl : 6+nl+vl]
			b = b[6+nl+vl:]
			if name == "WM/PICTURE" && typ == 1 {
				r.asfPicture(v)
				continue
			}
			fl, ok := asfFields[name]
			if !ok || fl == fLyrics && r.want&wantLyrics == 0 {
				continue
			}
			switch {
			case typ == 0:
				r.set(fl, utf16Text(v, false))
			case typ == 3 && len(v) >= 4:
				r.set(fl, strconv.Itoa(int(binary.LittleEndian.Uint32(v))))
			}
		}
	}
}

// asfPicture reads WM/Picture: a type, the data's length, a MIME type and a description in
// UTF-16LE, each NUL-ended, then the data.
func (r *result) asfPicture(v []byte) {
	if len(v) < 5 {
		return
	}
	kind, n := int(v[0]), int(binary.LittleEndian.Uint32(v[1:5]))
	rest := v[5:]
	mime, rest := cutText(encUTF16, rest)
	_, rest = cutText(encUTF16, rest)
	if n < 0 || n > len(rest) {
		return
	}
	data := rest[:n]
	r.picture(kind, utf16Text(mime, false), func() []byte { return data })
}
