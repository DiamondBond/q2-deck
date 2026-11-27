// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"strings"
)

// Vorbis comments (FLAC, Ogg Vorbis, Opus) and FLAC's own blocks.

var vorbisFields = map[string]field{
	"TITLE": fTitle, "ARTIST": fArtist, "ALBUM": fAlbum,
	"ALBUMARTIST": fAlbumArtist, "ALBUM ARTIST": fAlbumArtist, "ALBUM_ARTIST": fAlbumArtist,
	"GENRE": fGenre, "TRACKNUMBER": fTrack, "DISCNUMBER": fDisc,
	"DATE": fYear, "YEAR": fYear, "ORIGINALDATE": fYear,
	"LYRICS": fLyrics, "UNSYNCEDLYRICS": fLyrics,
}

// readComments reads a comment block from rd: a vendor string, then KEY=value comments, each with
// its little-endian length. A value is read only when the parse wants it, so a picture in a comment
// is skipped over unread unless asked for.
func (r *result) readComments(rd io.Reader) {
	var n32 [4]byte
	length := func() (int64, bool) {
		if _, err := io.ReadFull(rd, n32[:]); err != nil {
			return 0, false
		}
		return int64(binary.LittleEndian.Uint32(n32[:])), true
	}
	vendor, ok := length()
	if !ok || discard(rd, vendor) != nil {
		return
	}
	count, ok := length()
	if !ok {
		return
	}
	vals := map[field][]string{}
	for i := int64(0); i < count; i++ {
		n, ok := length()
		if !ok {
			break
		}
		head := make([]byte, min(n, 64))
		if _, err := io.ReadFull(rd, head); err != nil {
			break
		}
		rest := n - int64(len(head))
		eq := bytes.IndexByte(head, '=')
		key := ""
		if eq >= 0 {
			key = strings.ToUpper(string(head[:eq]))
		}
		f, known := vorbisFields[key]
		pic := key == "METADATA_BLOCK_PICTURE" || key == "COVERART"
		switch {
		case pic && r.want&wantPicture == 0:
			r.HasArt = true
		case pic && n <= maxPicture*2:
			b := append(head, make([]byte, rest)...)
			if _, err := io.ReadFull(rd, b[len(head):]); err != nil {
				return
			}
			raw, err := base64.StdEncoding.DecodeString(string(b[eq+1:]))
			if err != nil {
				continue
			}
			if key == "COVERART" {
				r.picture(3, "", func() []byte { return raw })
			} else if kind, mime, data, ok := flacPicture(raw); ok {
				r.picture(kind, mime, func() []byte { return data })
			}
			continue
		case known && n <= maxText && (f != fLyrics || r.want&wantLyrics != 0):
			b := append(head, make([]byte, rest)...)
			if _, err := io.ReadFull(rd, b[len(head):]); err != nil {
				return
			}
			if v := strings.TrimSpace(utf8Text(b[eq+1:])); v != "" {
				vals[f] = append(vals[f], v)
			}
			continue
		}
		if discard(rd, rest) != nil {
			break
		}
	}
	for f, v := range vals {
		if f == fTrack || f == fDisc || f == fYear || f == fLyrics {
			r.set(f, v[0])
		} else {
			r.set(f, joinValues(v))
		}
	}
}

func discard(rd io.Reader, n int64) error {
	if n <= 0 {
		return nil
	}
	if s, ok := rd.(io.Seeker); ok {
		_, err := s.Seek(n, io.SeekCurrent)
		return err
	}
	m, err := io.CopyN(io.Discard, rd, n)
	if m < n && err == nil {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// flacPicture reads a FLAC PICTURE block's body: the picture type, MIME type and data.
func flacPicture(b []byte) (kind int, mime string, data []byte, ok bool) {
	u32 := func() (int, bool) {
		if len(b) < 4 {
			return 0, false
		}
		v := int(binary.BigEndian.Uint32(b))
		b = b[4:]
		return v, v >= 0
	}
	kind, ok1 := u32()
	n, ok2 := u32()
	if !ok1 || !ok2 || n > len(b) {
		return
	}
	mime, b = strings.ToLower(string(b[:n])), b[n:]
	n, ok2 = u32()
	if !ok2 || n > len(b) {
		return
	}
	b = b[n:] // the description
	if len(b) < 16 {
		return
	}
	b = b[16:] // width, height, depth, colours
	n, ok2 = u32()
	if !ok2 || n > len(b) {
		return
	}
	return kind, mime, b[:n], true
}

// FLAC metadata block types.
const (
	flacStreamInfo = 0
	flacComment    = 4
	flacPictureBlk = 6
)

// parseFLAC reads a FLAC file's metadata blocks: STREAMINFO, VORBIS_COMMENT and PICTURE.
func parseFLAC(f io.ReaderAt, r *result) error {
	pos := int64(0)
	if parseID3v2(f, 0, r) { // a stray ID3v2 before fLaC; its fields stay second to the comments'
		pos = skipID3v2(f, 0)
	}
	var id3 Info
	id3, r.Info = r.Info, Info{HasArt: r.HasArt}
	if b := readAt(f, pos, 4); b == nil || string(b) != "fLaC" {
		return ErrUnknown
	}
	r.Codec = "FLAC"
	pos += 4
	for i := 0; i < 128; i++ {
		h := readAt(f, pos, 4)
		if h == nil {
			break
		}
		kind, n := h[0]&0x7f, int64(h[1])<<16|int64(h[2])<<8|int64(h[3])
		body := pos + 4
		switch kind {
		case flacStreamInfo:
			if si := readAt(f, body, 18); si != nil {
				r.SampleRate = int(si[10])<<12 | int(si[11])<<4 | int(si[12]>>4)
				r.Channels = int(si[12]>>1&7) + 1
				r.Bits = int(si[12]&1)<<4 | int(si[13]>>4) + 1
				total := int64(si[13]&15)<<32 | int64(binary.BigEndian.Uint32(si[14:18]))
				r.DurationMs = durMs(total, int64(r.SampleRate))
			}
		case flacComment:
			r.readComments(io.NewSectionReader(f, body, n))
		case flacPictureBlk:
			if k := readAt(f, body, 4); k != nil && n <= maxPicture {
				r.picture(int(binary.BigEndian.Uint32(k)), "", func() []byte {
					_, _, data, _ := flacPicture(readAt(f, body, int(n)))
					return data
				})
			}
		}
		pos = body + n
		if h[0]&0x80 != 0 {
			break
		}
	}
	r.fillFrom(id3)
	if r.DurationMs > 0 {
		r.Kbps = int((r.size - pos) * 8 / int64(r.DurationMs))
	}
	return nil
}

// fillFrom takes i's tags for the fields still empty.
func (r *result) fillFrom(i Info) {
	r.set(fTitle, i.Title)
	r.set(fArtist, i.Artist)
	r.set(fAlbum, i.Album)
	r.set(fAlbumArtist, i.AlbumArtist)
	r.set(fGenre, i.Genre)
	if r.Track == 0 {
		r.Track = i.Track
	}
	if r.Disc == 0 {
		r.Disc = i.Disc
	}
	if r.Year == 0 {
		r.Year = i.Year
	}
	r.HasArt = r.HasArt || i.HasArt
}
