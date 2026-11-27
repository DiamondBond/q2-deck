// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"strconv"
	"strings"
)

// ID3v2 (2.2, 2.3 and 2.4), the tag before an MP3's audio and inside WAV, AIFF and DSF files.

// id3Fields maps a text frame's id, 2.3/2.4's and 2.2's, to its field.
var id3Fields = map[string]field{
	"TIT2": fTitle, "TT2": fTitle,
	"TPE1": fArtist, "TP1": fArtist,
	"TALB": fAlbum, "TAL": fAlbum,
	"TPE2": fAlbumArtist, "TP2": fAlbumArtist,
	"TCON": fGenre, "TCO": fGenre,
	"TRCK": fTrack, "TRK": fTrack,
	"TPOS": fDisc, "TPA": fDisc,
	"TDRC": fYear, "TYER": fYear, "TYE": fYear, "TORY": fYear, "TDOR": fYear,
}

func synchsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// id3v2Size is the length of the ID3v2 tag at off, header and footer included; 0 when none is there.
func id3v2Size(f io.ReaderAt, off int64) int64 {
	h := readAt(f, off, 10)
	if h == nil || string(h[:3]) != "ID3" || h[3] < 2 || h[3] > 4 || h[6]|h[7]|h[8]|h[9] >= 0x80 {
		return 0
	}
	n := int64(10 + synchsafe(h[6:10]))
	if h[3] == 4 && h[5]&0x10 != 0 {
		n += 10 // the footer
	}
	return n
}

// skipID3v2 is the offset after any ID3v2 tags at off (some files carry two).
func skipID3v2(f io.ReaderAt, off int64) int64 {
	for i := 0; i < 4; i++ {
		n := id3v2Size(f, off)
		if n == 0 {
			break
		}
		off += n
	}
	return off
}

// parseID3v2 reads the ID3v2 tag at off into r; it reports whether one was there.
func parseID3v2(f io.ReaderAt, off int64, r *result) bool {
	h := readAt(f, off, 10)
	if h == nil || id3v2Size(f, off) == 0 {
		return false
	}
	ver, flags, size := h[3], h[5], int64(synchsafe(h[6:10]))
	body := io.NewSectionReader(f, off+10, size)
	var src io.ReaderAt = body
	if flags&0x80 != 0 && ver < 4 { // the whole tag unsynchronised: undo it in memory
		if size > maxTag {
			return true
		}
		b := make([]byte, size)
		if n, _ := body.ReadAt(b, 0); n < len(b) {
			b = b[:n]
		}
		b = unsync(b)
		src, size = bytes.NewReader(b), int64(len(b))
	}
	pos := int64(0)
	if flags&0x40 != 0 { // an extended header
		e := readAt(src, 0, 4)
		if e == nil {
			return true
		}
		if ver == 3 {
			pos = 4 + int64(binary.BigEndian.Uint32(e))
		} else if ver == 4 {
			pos = int64(synchsafe(e))
		}
	}
	allUnsync := ver == 4 && flags&0x80 != 0
	hlen, idLen := int64(10), 4
	if ver == 2 {
		hlen, idLen = 6, 3
	}
	for pos+hlen <= size {
		fh := readAt(src, pos, int(hlen))
		if fh == nil || !frameID(fh[:idLen]) {
			break
		}
		var id string
		var n int64
		var fflags uint16
		switch ver {
		case 2:
			id, n = string(fh[:3]), int64(fh[3])<<16|int64(fh[4])<<8|int64(fh[5])
		case 3:
			id, n, fflags = string(fh[:4]), int64(binary.BigEndian.Uint32(fh[4:8])), binary.BigEndian.Uint16(fh[8:])
		default:
			id, fflags = string(fh[:4]), binary.BigEndian.Uint16(fh[8:])
			n = int64(synchsafe(fh[4:8]))
			if plain := int64(binary.BigEndian.Uint32(fh[4:8])); plain != n && !nextFrameAt(src, pos+hlen+n, size) &&
				nextFrameAt(src, pos+hlen+plain, size) {
				n = plain // iTunes wrote 2.4 sizes without synchsafe bytes
			}
		}
		pos += hlen
		if n <= 0 || pos+n > size {
			break
		}
		r.id3Frame(src, ver, id, fflags, allUnsync, pos, n)
		pos += n
	}
	return true
}

// frameID is whether b (3 or 4 bytes) is a frame id: capitals and digits, a space allowed last
// (old iTunes wrote "COM ").
func frameID(b []byte) bool {
	if len(b) < 3 {
		return false
	}
	for i, c := range b {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ' ' && i == len(b)-1) {
			return false
		}
	}
	return true
}

// nextFrameAt is whether a frame, the padding or the tag's end is at pos.
func nextFrameAt(src io.ReaderAt, pos, size int64) bool {
	if pos == size {
		return true
	}
	b := readAt(src, pos, 4)
	return b != nil && (b[0] == 0 || frameID(b))
}

// id3Frame reads one frame's body, n bytes at pos, when its id is one the parse wants.
func (r *result) id3Frame(src io.ReaderAt, ver byte, id string, flags uint16, allUnsync bool, pos, n int64) {
	isPic := id == "APIC" || id == "PIC"
	isLyr := id == "USLT" || id == "ULT"
	_, isText := id3Fields[id]
	if !isPic && !isLyr && !isText && id != "TXXX" && id != "TXX" {
		return
	}
	if isPic && r.want&wantPicture == 0 {
		r.HasArt = true
		return
	}
	if isLyr && r.want&wantLyrics == 0 || isPic && n > maxPicture || !isPic && n > maxText {
		return
	}
	b := readAt(src, pos, int(n))
	if b = frameBody(b, ver, flags, allUnsync); len(b) < 1 {
		return
	}
	enc, b := b[0], b[1:]
	switch {
	case isText:
		v := id3Text(enc, b)
		if len(v) == 0 {
			return
		}
		f := id3Fields[id]
		if f == fGenre {
			for i := range v {
				v[i] = genreName(v[i])
			}
		}
		if f == fTrack || f == fDisc || f == fYear {
			r.set(f, v[0])
		} else {
			r.set(f, joinValues(v))
		}
	case id == "TXXX" || id == "TXX":
		desc, val := cutText(enc, b)
		d := strings.ToUpper(strings.Join(id3Text(enc, desc), ""))
		if d == "ALBUMARTIST" || d == "ALBUM ARTIST" || d == "ALBUM_ARTIST" {
			r.set(fAlbumArtist, joinValues(id3Text(enc, val)))
		}
	case isLyr:
		if len(b) < 3 {
			return
		}
		_, text := cutText(enc, b[3:]) // the language, then a description
		r.set(fLyrics, strings.Join(id3Text(enc, text), "\n"))
	case isPic:
		var mime string
		if id == "PIC" {
			if len(b) < 4 {
				return
			}
			mime, b = "image/"+strings.ToLower(string(b[:3])), b[3:]
		} else {
			m, rest := cutText(encLatin1, b)
			mime, b = strings.ToLower(latin1(m)), rest
		}
		if len(b) < 1 {
			return
		}
		kind := int(b[0])
		_, data := cutText(enc, b[1:])
		r.picture(kind, mime, func() []byte { return data })
	}
}

// frameBody is a frame's data with its flags' additions removed: grouping and data length bytes,
// unsynchronisation and zlib compression. nil for an encrypted frame.
func frameBody(b []byte, ver byte, flags uint16, allUnsync bool) []byte {
	var compressed bool
	switch ver {
	case 3:
		if flags&0x40 != 0 {
			return nil
		}
		if flags&0x80 != 0 {
			compressed = true
			if len(b) < 4 {
				return nil
			}
			b = b[4:]
		}
		if flags&0x20 != 0 && len(b) > 0 {
			b = b[1:]
		}
	case 4:
		if flags&0x04 != 0 {
			return nil
		}
		if flags&0x40 != 0 && len(b) > 0 {
			b = b[1:]
		}
		if flags&0x01 != 0 && len(b) >= 4 {
			b = b[4:]
		}
		if flags&0x02 != 0 || allUnsync {
			b = unsync(b)
		}
		compressed = flags&0x08 != 0
	}
	if compressed {
		zr, err := zlib.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil
		}
		out, _ := io.ReadAll(io.LimitReader(zr, maxPicture))
		return out
	}
	return b
}

// unsync undoes ID3's unsynchronisation: each FF 00 back to FF.
func unsync(b []byte) []byte {
	if bytes.Index(b, []byte{0xFF, 0x00}) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return out
}

// parseID3v1 reads the 128-byte ID3v1 tag at a file's end, for what ID3v2 didn't give.
func parseID3v1(f io.ReaderAt, size int64, r *result) bool {
	if size < 128 {
		return false
	}
	b := readAt(f, size-128, 128)
	if b == nil || string(b[:3]) != "TAG" {
		return false
	}
	str := func(p []byte) string {
		if i := bytes.IndexByte(p, 0); i >= 0 {
			p = p[:i]
		}
		return utf8Text(bytes.TrimRight(p, " "))
	}
	r.set(fTitle, str(b[3:33]))
	r.set(fArtist, str(b[33:63]))
	r.set(fAlbum, str(b[63:93]))
	r.set(fYear, str(b[93:97]))
	if b[125] == 0 && b[126] != 0 {
		r.set(fTrack, strconv.Itoa(int(b[126])))
	}
	if int(b[127]) < len(genres) {
		r.set(fGenre, genres[b[127]])
	}
	return true
}

// genreName turns ID3's numbered genres ("(17)", "17", "(17)Rock") into their names.
func genreName(s string) string {
	if strings.HasPrefix(s, "(") {
		if i := strings.IndexByte(s, ')'); i > 0 {
			if rest := strings.TrimSpace(s[i+1:]); rest != "" {
				return rest
			}
			s = s[1:i]
		}
	}
	switch s {
	case "RX":
		return "Remix"
	case "CR":
		return "Cover"
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n >= 0 && n < len(genres) {
			return genres[n]
		}
		return ""
	}
	return s
}

// genres is ID3v1's list, with Winamp's additions.
var genres = []string{
	"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop", "Jazz", "Metal",
	"New Age", "Oldies", "Other", "Pop", "R&B", "Rap", "Reggae", "Rock", "Techno", "Industrial",
	"Alternative", "Ska", "Death Metal", "Pranks", "Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop",
	"Vocal", "Jazz+Funk", "Fusion", "Trance", "Classical", "Instrumental", "Acid", "House", "Game",
	"Sound Clip", "Gospel", "Noise", "Alternative Rock", "Bass", "Soul", "Punk", "Space", "Meditative",
	"Instrumental Pop", "Instrumental Rock", "Ethnic", "Gothic", "Darkwave", "Techno-Industrial",
	"Electronic", "Pop-Folk", "Eurodance", "Dream", "Southern Rock", "Comedy", "Cult", "Gangsta",
	"Top 40", "Christian Rap", "Pop/Funk", "Jungle", "Native American", "Cabaret", "New Wave",
	"Psychedelic", "Rave", "Showtunes", "Trailer", "Lo-Fi", "Tribal", "Acid Punk", "Acid Jazz", "Polka",
	"Retro", "Musical", "Rock & Roll", "Hard Rock", "Folk", "Folk-Rock", "National Folk", "Swing",
	"Fast Fusion", "Bebop", "Latin", "Revival", "Celtic", "Bluegrass", "Avantgarde", "Gothic Rock",
	"Progressive Rock", "Psychedelic Rock", "Symphonic Rock", "Slow Rock", "Big Band", "Chorus",
	"Easy Listening", "Acoustic", "Humour", "Speech", "Chanson", "Opera", "Chamber Music", "Sonata",
	"Symphony", "Booty Bass", "Primus", "Porn Groove", "Satire", "Slow Jam", "Club", "Tango", "Samba",
	"Folklore", "Ballad", "Power Ballad", "Rhythmic Soul", "Freestyle", "Duet", "Punk Rock", "Drum Solo",
	"A Cappella", "Euro-House", "Dance Hall", "Goa", "Drum & Bass", "Club-House", "Hardcore Techno",
	"Terror", "Indie", "BritPop", "Afro-Punk", "Polsk Punk", "Beat", "Christian Gangsta Rap",
	"Heavy Metal", "Black Metal", "Crossover", "Contemporary Christian", "Christian Rock", "Merengue",
	"Salsa", "Thrash Metal", "Anime", "J-Pop", "Synthpop", "Abstract", "Art Rock", "Baroque", "Bhangra",
	"Big Beat", "Breakbeat", "Chillout", "Downtempo", "Dub", "EBM", "Eclectic", "Electro",
	"Electroclash", "Emo", "Experimental", "Garage", "Global", "IDM", "Illbient", "Industro-Goth",
	"Jam Band", "Krautrock", "Leftfield", "Lounge", "Math Rock", "New Romantic", "Nu-Breakz",
	"Post-Punk", "Post-Rock", "Psytrance", "Shoegaze", "Space Rock", "Trop Rock", "World Music",
	"Neoclassical", "Audiobook", "Audio Theatre", "Neue Deutsche Welle", "Podcast", "Indie Rock",
	"G-Funk", "Dubstep", "Garage Rock", "Psybient",
}
