// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The songs testdata/make.sh makes: a second of silence, tagged alike.
func TestFiles(t *testing.T) {
	for _, tc := range []struct {
		file              string
		codec             string
		rate, bits, chan_ int
		ms                int // ± 50
		art               bool
		title, aa         string
	}{
		{"song-v23.mp3", "MP3", 44100, 0, 2, 1044, true, "Song", "Band"},
		{"song-v24-cbr.mp3", "MP3", 44100, 0, 2, 1044, false, "Ünïcode ½", "Band"},
		{"song.flac", "FLAC", 44100, 16, 2, 1000, true, "Song", "Band"},
		{"song.ogg", "Vorbis", 44100, 0, 2, 1000, false, "Song", "Band"},
		{"song.opus", "Opus", 48000, 0, 2, 1000, false, "Song", "Band"},
		{"song.m4a", "AAC", 44100, 0, 2, 1023, true, "Song", "Band"},
		{"song-alac.m4a", "ALAC", 44100, 16, 2, 1000, false, "Song", "Band"},
		{"song.wav", "WAV", 8000, 16, 1, 1000, false, "Song", ""}, // LIST INFO has no album artist
		{"song.aiff", "AIFF", 8000, 24, 1, 1000, false, "Song", "Band"},
		{"song.wv", "WavPack", 44100, 8, 2, 1000, false, "Song", "Band"}, // silence packs to 8 bits
		{"song.wma", "WMA", 44100, 0, 2, 1021, false, "Song", "Band"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			i, err := Read(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if i.Codec != tc.codec || i.SampleRate != tc.rate || i.Bits != tc.bits || i.Channels != tc.chan_ ||
				i.HasArt != tc.art || i.DurationMs < tc.ms-50 || i.DurationMs > tc.ms+50 {
				t.Errorf("format: %+v", i)
			}
			if i.Title != tc.title || i.Artist != "Artist" || i.Album != "Album" || i.AlbumArtist != tc.aa ||
				i.Genre != "Rock" || i.Track != 3 {
				t.Errorf("tags: %+v", i)
			}
			if tc.file != "song.wma" && i.Year != 2001 { // ffmpeg writes a WMA's date under its own name
				t.Errorf("year: %d", i.Year)
			}
			if tc.file != "song.wav" && i.Disc != 2 {
				t.Errorf("disc: %d", i.Disc)
			}
			p, err := ReadPicture(filepath.Join("testdata", tc.file))
			if err != nil || (p != nil) != tc.art || p != nil && p.MIME != sniffImage(p.Data) {
				t.Errorf("picture: %v %v", p, err)
			}
		})
	}
}

// Cut short anywhere, a file still parses without a panic.
func TestTruncated(t *testing.T) {
	files, _ := filepath.Glob("testdata/song*")
	dir := t.TempDir()
	for _, f := range files {
		b, _ := os.ReadFile(f)
		step := max(1, len(b)/200)
		for n := 0; n < len(b); n += step {
			p := filepath.Join(dir, "cut"+filepath.Ext(f))
			os.WriteFile(p, b[:n], 0o644)
			if _, err := parse(p, wantPicture|wantLyrics); err != nil && err != ErrUnknown && err != errOgg {
				if _, ok := err.(*os.PathError); !ok {
					t.Errorf("%s cut at %d: %v", f, n, err)
				}
			}
		}
	}
}

func syncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// id3 builds an ID3v2 tag of version ver from frames (already in that version's layout).
func id3(ver byte, flags byte, frames ...[]byte) []byte {
	body := bytes.Join(frames, nil)
	return append(append([]byte{'I', 'D', '3', ver, 0, flags}, syncsafe(len(body))...), body...)
}

func frame23(id string, body []byte) []byte {
	h := make([]byte, 10)
	copy(h, id)
	binary.BigEndian.PutUint32(h[4:], uint32(len(body)))
	return append(h, body...)
}

func frame22(id string, body []byte) []byte {
	n := len(body)
	return append([]byte{id[0], id[1], id[2], byte(n >> 16), byte(n >> 8), byte(n)}, body...)
}

func utf16le(s string, bom bool) []byte {
	var b []byte
	if bom {
		b = []byte{0xFF, 0xFE}
	}
	for _, r := range s {
		b = append(b, byte(r), byte(r>>8))
	}
	return b
}

// readBytes parses b as a file named name.
func readBytes(t *testing.T, name string, b []byte, w want) *result {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	os.WriteFile(p, b, 0o644)
	r, err := parse(p, w)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestID3v22(t *testing.T) {
	tag := id3(2, 0,
		frame22("TT2", []byte("\x00Old Song")),
		frame22("TP1", []byte("\x00Old Artist")),
		frame22("TCO", []byte("\x00(17)")),
		frame22("TRK", []byte("\x007/9")),
		frame22("PIC", append([]byte("\x00PNG\x03desc\x00"), "\x89PNG\r\n\x1a\n...."...)))
	r := readBytes(t, "a.mp3", tag, wantPicture)
	if r.Title != "Old Song" || r.Artist != "Old Artist" || r.Genre != "Rock" || r.Track != 7 || !r.HasArt ||
		r.pic == nil || r.pic.MIME != "image/png" {
		t.Fatalf("%+v %+v", r.Info, r.pic)
	}
}

// A v2.3 tag unsynchronised whole, with UTF-16 text, a TXXX album artist and lyrics.
func TestID3v23Unsync(t *testing.T) {
	title := append([]byte{encUTF16}, utf16le("Ÿes", true)...) // Ÿ is U+0178: 78 01, after the BOM's FF FE
	lyr := append([]byte{encUTF8, 'e', 'n', 'g', 0}, "[00:01.50]la"...)
	tag := id3(3, 0x80,
		frame23("TIT2", title),
		frame23("TXXX", append([]byte{encLatin1}, "ALBUM ARTIST\x00The Band"...)),
		frame23("TYER", []byte("\x001999")),
		frame23("USLT", lyr))
	// Unsynchronise: FF followed by 00 or E0+ gets a 00 after it.
	body := tag[10:]
	var u []byte
	for i, c := range body {
		u = append(u, c)
		if c == 0xFF && (i+1 == len(body) || body[i+1] == 0 || body[i+1] >= 0xE0) {
			u = append(u, 0)
		}
	}
	tag = append(append(tag[:6:6], syncsafe(len(u))...), u...)
	r := readBytes(t, "a.mp3", tag, wantLyrics)
	if r.Title != "Ÿes" || r.AlbumArtist != "The Band" || r.Year != 1999 || r.lyrics != "[00:01.50]la" {
		t.Fatalf("%+v %q", r.Info, r.lyrics)
	}
}

// iTunes wrote v2.4 frame sizes as plain integers: a size of 200 reads wrong as synchsafe.
func TestID3v24PlainSizes(t *testing.T) {
	long := bytes.Repeat([]byte("x"), 199)
	f1 := frame23("TIT2", append([]byte{encUTF8}, long...)) // 200 bytes: 0x000000C8, not synchsafe
	f2 := frame23("TPE1", []byte("\x03Who"))
	r := readBytes(t, "a.mp3", id3(4, 0, f1, f2), 0)
	if len(r.Title) != 199 || r.Artist != "Who" {
		t.Fatalf("%+v", r.Info)
	}
}

func TestID3v1(t *testing.T) {
	v1 := make([]byte, 128)
	copy(v1, "TAG")
	copy(v1[3:], "Title")
	copy(v1[33:], "Artist")
	copy(v1[63:], "Album")
	copy(v1[93:], "1987")
	v1[126], v1[127] = 4, 9 // track 4, Metal
	r := readBytes(t, "a.mp3", append(make([]byte, 1000), v1...), 0)
	if r.Title != "Title" || r.Artist != "Artist" || r.Album != "Album" || r.Year != 1987 || r.Track != 4 ||
		r.Genre != "Metal" {
		t.Fatalf("%+v", r.Info)
	}
}

func TestDSF(t *testing.T) {
	tag := id3(3, 0, frame23("TIT2", []byte("\x00DSD Song")))
	b := make([]byte, 28+52+1000)
	copy(b, "DSD ")
	binary.LittleEndian.PutUint64(b[4:], 28)
	binary.LittleEndian.PutUint64(b[20:], uint64(len(b))) // the metadata after the data
	f := b[28:]
	copy(f, "fmt ")
	binary.LittleEndian.PutUint32(f[24:], 2)
	binary.LittleEndian.PutUint32(f[28:], 2822400)
	binary.LittleEndian.PutUint32(f[32:], 1)
	binary.LittleEndian.PutUint64(f[36:], 2822400*3) // 3 s
	r := readBytes(t, "a.dsf", append(b, tag...), 0)
	if r.Codec != "DSD64" || r.DurationMs != 3000 || r.Channels != 2 || r.Bits != 1 || r.Title != "DSD Song" {
		t.Fatalf("%+v", r.Info)
	}
}

func TestDFF(t *testing.T) {
	chunk := func(id string, body []byte) []byte {
		h := make([]byte, 12)
		copy(h, id)
		binary.BigEndian.PutUint64(h[4:], uint64(len(body)))
		return append(h, body...)
	}
	fs := chunk("FS  ", []byte{0, 0x2B, 0x11, 0x00}) // 2822400
	ch := chunk("CHNL", []byte{0, 2, 'S', 'L', 'F', 'T', 'S', 'R', 'G', 'T'})
	prop := chunk("PROP", append([]byte("SND "), append(fs, ch...)...))
	audio := chunk("DSD ", make([]byte, 2822400/8*2)) // 1 s of two channels
	body := append(append([]byte("DSD "), prop...), audio...)
	file := append([]byte("FRM8"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(file[4:], uint64(len(body)))
	r := readBytes(t, "a.dff", append(file, body...), 0)
	if r.Codec != "DSD64" || r.DurationMs != 1000 || r.Channels != 2 {
		t.Fatalf("%+v", r.Info)
	}
}

// Monkey's Audio 3.99: its descriptor and header, and an APEv2 tag with a cover.
func TestAPE(t *testing.T) {
	d := make([]byte, 52+24)
	copy(d, "MAC ")
	binary.LittleEndian.PutUint16(d[4:], 3990)
	binary.LittleEndian.PutUint32(d[8:], 52)
	h := d[52:]
	binary.LittleEndian.PutUint32(h[4:], 73728)  // blocks per frame
	binary.LittleEndian.PutUint32(h[8:], 44100)  // the final frame's
	binary.LittleEndian.PutUint32(h[12:], 3)     // frames: 2 × 73728 + 44100 blocks
	binary.LittleEndian.PutUint16(h[16:], 24)    // bits
	binary.LittleEndian.PutUint16(h[18:], 2)     // channels
	binary.LittleEndian.PutUint32(h[20:], 44100) // rate
	item := func(key string, flags uint32, val []byte) []byte {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint32(b, uint32(len(val)))
		binary.LittleEndian.PutUint32(b[4:], flags)
		return append(append(append(b, key...), 0), val...)
	}
	items := append(item("Title", 0, []byte("Monkey")), item("Cover Art (Front)", 2,
		append([]byte("c.jpg\x00"), 0xFF, 0xD8, 0xFF, 0xE0, 1, 2))...)
	foot := make([]byte, 32)
	copy(foot, "APETAGEX")
	binary.LittleEndian.PutUint32(foot[8:], 2000)
	binary.LittleEndian.PutUint32(foot[12:], uint32(len(items)+32))
	binary.LittleEndian.PutUint32(foot[16:], 2)
	file := append(append(append(d, make([]byte, 100)...), items...), foot...)
	r := readBytes(t, "a.ape", file, wantPicture)
	want := (2*73728 + 44100) * 1000 / 44100
	if r.Codec != "APE" || r.DurationMs != want || r.Bits != 24 || r.Title != "Monkey" || !r.HasArt ||
		r.pic == nil || r.pic.MIME != "image/jpeg" {
		t.Fatalf("%+v %v", r.Info, r.pic)
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]int{"2001-05-02": 2001, "May 1999": 1999, "20": 0, "12345": 0, "": 0} {
		if got := year(in); got != want {
			t.Errorf("year(%q) = %d", in, got)
		}
	}
	for in, want := range map[string]string{"(17)": "Rock", "17": "Rock", "(17)Rock & Roll": "Rock & Roll",
		"Shoegaze": "Shoegaze", "(RX)": "Remix", "999": ""} {
		if got := genreName(in); got != want {
			t.Errorf("genreName(%q) = %q", in, got)
		}
	}
	if got := extended([]byte{0x40, 0x0E, 0xAC, 0x44, 0, 0, 0, 0, 0, 0}); got != 44100 {
		t.Errorf("extended: %d", got)
	}
	if v := id3Text(encUTF16BE, []byte{0, 'a', 0, 0, 0, 'b'}); len(v) != 2 || v[0] != "a" || v[1] != "b" {
		t.Errorf("id3Text: %q", v)
	}
	if !IsAudio("x.FLAC") || IsAudio("x.jpg") {
		t.Error("IsAudio")
	}
}

func TestJoinValues(t *testing.T) {
	for in, want := range map[string]string{"Björk|Björk": "Björk", "A|B|a|B": "A, B", "A": "A"} {
		if got := joinValues(strings.Split(in, "|")); got != want {
			t.Errorf("joinValues(%q) = %q, want %q", in, got, want)
		}
	}
}
