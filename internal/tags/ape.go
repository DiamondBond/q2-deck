// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
)

// APEv2 tags (Monkey's Audio, WavPack, some MP3s) and the two formats' headers.

var apeFields = map[string]field{
	"title": fTitle, "artist": fArtist, "album": fAlbum,
	"album artist": fAlbumArtist, "albumartist": fAlbumArtist, "album_artist": fAlbumArtist,
	"genre": fGenre, "track": fTrack, "disc": fDisc, "discnumber": fDisc,
	"year": fYear, "date": fYear, "lyrics": fLyrics, "unsyncedlyrics": fLyrics,
}

// parseAPETag reads the APEv2 tag that ends at end, and is its length, header included; 0 for none.
func parseAPETag(f io.ReaderAt, end int64, r *result) int64 {
	foot := readAt(f, end-32, 32)
	if foot == nil || string(foot[:8]) != "APETAGEX" {
		return 0
	}
	size := int64(binary.LittleEndian.Uint32(foot[12:16]))
	count := int(binary.LittleEndian.Uint32(foot[16:20]))
	flags := binary.LittleEndian.Uint32(foot[20:24])
	if size < 32 || size > end {
		return 0
	}
	total := size
	if flags&(1<<31) != 0 {
		total += 32
	}
	if size-32 > maxTag {
		return total
	}
	items := readAt(f, end-size, int(size-32))
	for i := 0; i < count && len(items) >= 9; i++ {
		n := int(binary.LittleEndian.Uint32(items[:4]))
		iflags := binary.LittleEndian.Uint32(items[4:8])
		k := bytes.IndexByte(items[8:], 0)
		if k < 0 || n < 0 || 8+k+1+n > len(items) {
			break
		}
		key := strings.ToLower(string(items[8 : 8+k]))
		val := items[8+k+1 : 8+k+1+n]
		items = items[8+k+1+n:]
		if strings.HasPrefix(key, "cover art") && iflags&6 == 2 { // binary: a file name, NUL, the picture
			kind := 0
			if key == "cover art (front)" {
				kind = 3
			}
			if j := bytes.IndexByte(val, 0); j >= 0 {
				data := val[j+1:]
				r.picture(kind, "", func() []byte { return bytes.Clone(data) })
			}
			continue
		}
		if fl, ok := apeFields[key]; ok && iflags&6 == 0 {
			var vals []string
			for _, v := range splitByte(val, 0) {
				if s := strings.TrimSpace(utf8Text(v)); s != "" {
					vals = append(vals, s)
				}
			}
			r.set(fl, joinValues(vals))
		}
	}
	return total
}

// parseAPE reads Monkey's Audio: its descriptor and header (or the header alone, before 3.98), and
// its tags at the end.
func parseAPE(f io.ReaderAt, r *result) error {
	start := skipID3v2(f, 0)
	r.trailingTags(f)
	r.Codec = "APE"
	h := readAt(f, start, 76)
	if h == nil || string(h[:4]) != "MAC " {
		return nil
	}
	version := int(binary.LittleEndian.Uint16(h[4:6]))
	var blocksPerFrame, finalBlocks, frames int64
	if version >= 3980 {
		desc := int64(binary.LittleEndian.Uint32(h[8:12]))
		hd := readAt(f, start+desc, 24)
		if hd == nil {
			return nil
		}
		blocksPerFrame = int64(binary.LittleEndian.Uint32(hd[4:8]))
		finalBlocks = int64(binary.LittleEndian.Uint32(hd[8:12]))
		frames = int64(binary.LittleEndian.Uint32(hd[12:16]))
		r.Bits = int(binary.LittleEndian.Uint16(hd[16:18]))
		r.Channels = int(binary.LittleEndian.Uint16(hd[18:20]))
		r.SampleRate = int(binary.LittleEndian.Uint32(hd[20:24]))
	} else {
		compression := int(binary.LittleEndian.Uint16(h[6:8]))
		flags := binary.LittleEndian.Uint16(h[8:10])
		r.Channels = int(binary.LittleEndian.Uint16(h[10:12]))
		r.SampleRate = int(binary.LittleEndian.Uint32(h[12:16]))
		frames = int64(binary.LittleEndian.Uint32(h[24:28]))
		finalBlocks = int64(binary.LittleEndian.Uint32(h[28:32]))
		switch {
		case version >= 3950:
			blocksPerFrame = 73728 * 4
		case version >= 3900 || version >= 3800 && compression == 4000:
			blocksPerFrame = 73728
		default:
			blocksPerFrame = 9216
		}
		switch {
		case flags&1 != 0:
			r.Bits = 8
		case flags&8 != 0:
			r.Bits = 24
		default:
			r.Bits = 16
		}
	}
	if frames > 0 {
		r.DurationMs = durMs((frames-1)*blocksPerFrame+finalBlocks, int64(r.SampleRate))
	}
	return nil
}

var wavpackRates = []int{6000, 8000, 9600, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000, 64000,
	88200, 96000, 192000}

// parseWavPack reads the first block's header and the APEv2 tag at the end.
func parseWavPack(f io.ReaderAt, r *result) error {
	r.trailingTags(f)
	r.Codec = "WavPack"
	h := readAt(f, 0, 32)
	if h == nil || string(h[:4]) != "wvpk" {
		return nil
	}
	total := int64(binary.LittleEndian.Uint32(h[12:16]))
	flags := binary.LittleEndian.Uint32(h[24:28])
	r.Bits = int(flags&3+1) * 8
	r.Channels = 2
	if flags&4 != 0 {
		r.Channels = 1
	}
	if i := int(flags>>23) & 15; i < len(wavpackRates) {
		r.SampleRate = wavpackRates[i]
	}
	if total != 0xFFFFFFFF {
		r.DurationMs = durMs(total, int64(r.SampleRate))
	}
	return nil
}
