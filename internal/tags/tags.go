// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package tags reads what a song file says about itself: its tags (ID3v1 and v2, Vorbis comments,
// MP4 items, APEv2, ASF), how long it plays and how it is encoded, and whether it holds a picture.
// It reads only the parts of the file it needs, through ReadAt, so a song's embedded art or its audio
// is never loaded unless asked for. Every parser takes the file as untrusted: a malformed one gives
// what could be read, never a panic.
package tags

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Info is a song's tags and format.
type Info struct {
	Title, Artist, Album, AlbumArtist, Genre string
	Track, Disc, Year                        int

	DurationMs int
	Codec      string // "FLAC", "MP3", "AAC", "ALAC", "Vorbis", "Opus", "WAV", "AIFF", "DSD", "APE", "WavPack", "WMA"
	SampleRate int
	Bits       int // 0 for a lossy codec
	Channels   int
	Kbps       int

	HasArt bool // an embedded picture
}

// Picture is an embedded picture's bytes and MIME type.
type Picture struct {
	MIME string
	Data []byte
}

// Limits on what is read into memory.
const (
	maxPicture = 16 << 20 // an embedded picture
	maxText    = 1 << 20  // a text frame or comment (lyrics)
	maxTag     = 16 << 20 // an ID3v2 tag read whole (unsynchronised)
)

var ErrUnknown = errors.New("tags: not a song file this package reads")

// what a parse collects beyond Info.
type want uint8

const (
	wantPicture want = 1 << iota
	wantLyrics
)

// result is a parse's state: Info filled in as fields are found (the first value of a field wins,
// so a format's main tag is read before its fallbacks), and the picture and lyrics when wanted.
type result struct {
	Info
	want    want
	pic     *Picture
	picKind int // the picture's type (3 the front cover), -1 for none yet
	lyrics  string
	size    int64 // the file's
}

type field int

const (
	fTitle field = iota
	fArtist
	fAlbum
	fAlbumArtist
	fGenre
	fTrack
	fDisc
	fYear
	fLyrics
)

// set fills f with v unless it already has a value.
func (r *result) set(f field, v string) {
	v = strings.TrimSpace(strings.TrimRight(v, "\x00"))
	if v == "" {
		return
	}
	str := func(p *string) {
		if *p == "" {
			*p = v
		}
	}
	num := func(p *int, n int) {
		if *p == 0 && n > 0 {
			*p = n
		}
	}
	switch f {
	case fTitle:
		str(&r.Title)
	case fArtist:
		str(&r.Artist)
	case fAlbum:
		str(&r.Album)
	case fAlbumArtist:
		str(&r.AlbumArtist)
	case fGenre:
		str(&r.Genre)
	case fTrack:
		num(&r.Track, leadingInt(v))
	case fDisc:
		num(&r.Disc, leadingInt(v))
	case fYear:
		num(&r.Year, year(v))
	case fLyrics:
		if r.lyrics == "" {
			r.lyrics = v
		}
	}
}

// picture offers an embedded picture of kind (an ID3 picture type): a front cover (3) replaces any
// other kind kept so far, else the first one stays. data is called only when it will be kept, so a
// caller not wanting the picture never reads it.
func (r *result) picture(kind int, mime string, data func() []byte) {
	r.HasArt = true
	if r.want&wantPicture == 0 || (r.picKind == 3 || (r.picKind >= 0 && kind != 3)) {
		return
	}
	b := data()
	if len(b) == 0 {
		return
	}
	if m := sniffImage(b); m != "" {
		mime = m
	}
	r.pic, r.picKind = &Picture{MIME: mime, Data: b}, kind
}

// sniffImage is "image/jpeg" or "image/png" by b's first bytes, "" for neither.
func sniffImage(b []byte) string {
	switch {
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	case len(b) > 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	}
	return ""
}

// leadingInt is the number s starts with ("3/12" is 3), 0 without one.
func leadingInt(s string) int {
	s = strings.TrimSpace(s)
	n := 0
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9' && n < 1e8; i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// year is the first four-digit run in a date ("2001-05-02", "May 2001"), 0 without one.
func year(s string) int {
	run := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			if run++; run == 4 && (i+1 == len(s) || s[i+1] < '0' || s[i+1] > '9') {
				y, _ := strconv.Atoi(s[i-3 : i+1])
				if y >= 1000 {
					return y
				}
			}
		} else {
			run = 0
		}
	}
	return 0
}

// parser reads one format from f into r.
type parser func(f io.ReaderAt, r *result) error

var byExt = map[string]parser{
	".mp3": parseMPEG, ".mp2": parseMPEG, ".mpga": parseMPEG,
	".flac": parseFLAC,
	".ogg":  parseOgg, ".oga": parseOgg, ".opus": parseOgg,
	".m4a": parseMP4, ".mp4": parseMP4, ".m4b": parseMP4, ".alac": parseMP4,
	".aac": parseADTS,
	".wav": parseWAV,
	".aif": parseAIFF, ".aiff": parseAIFF, ".aifc": parseAIFF,
	".dsf": parseDSF, ".dff": parseDFF,
	".ape": parseAPE, ".wv": parseWavPack,
	".wma": parseASF,
}

// IsAudio is whether name's extension is one of the song files this package reads.
func IsAudio(name string) bool {
	_, ok := byExt[strings.ToLower(filepath.Ext(name))]
	return ok
}

// Read is the song file's tags and format. Fields it can't find are left empty.
func Read(path string) (Info, error) {
	r, err := parse(path, 0)
	if err != nil {
		return Info{}, err
	}
	return r.Info, nil
}

// ReadPicture is the song's embedded picture, the front cover when there are several; nil without one.
func ReadPicture(path string) (*Picture, error) {
	r, err := parse(path, wantPicture)
	if err != nil {
		return nil, err
	}
	return r.pic, nil
}

// ReadLyrics is the song's lyrics tag (ID3's USLT, a LYRICS or UNSYNCEDLYRICS comment, MP4's ©lyr);
// "" without one.
func ReadLyrics(path string) (string, error) {
	r, err := parse(path, wantLyrics)
	if err != nil {
		return "", err
	}
	return r.lyrics, nil
}

func parse(path string, w want) (r *result, err error) {
	p := byExt[strings.ToLower(filepath.Ext(path))]
	if p == nil {
		return nil, ErrUnknown
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r = &result{want: w, picKind: -1, size: st.Size()}
	defer func() {
		if p := recover(); p != nil { // a parser's bug on a strange file costs that file, not the scan
			r, err = nil, fmt.Errorf("tags: %s: %v", filepath.Base(path), p)
		}
	}()
	if err := p(f, r); err != nil {
		return nil, err
	}
	r.finish()
	return r, nil
}

// finish fills Kbps from the size and length when the format didn't say.
func (r *result) finish() {
	if r.Kbps == 0 && r.DurationMs > 0 && r.size > 0 {
		r.Kbps = int(r.size * 8 / int64(r.DurationMs))
	}
}

// readAt is n bytes of f at off, or nil when they aren't all there.
func readAt(f io.ReaderAt, off int64, n int) []byte {
	if n < 0 || off < 0 {
		return nil
	}
	b := make([]byte, n)
	if m, _ := f.ReadAt(b, off); m < n {
		return nil
	}
	return b
}

// durMs is samples at rate as milliseconds, integer only.
func durMs(samples, rate int64) int {
	if rate <= 0 || samples <= 0 {
		return 0
	}
	return int(samples * 1000 / rate)
}
