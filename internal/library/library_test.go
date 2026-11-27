// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/tags"
)

func song(rel, title, artist, album, aa string, disc, no, year int) entry {
	return entry{file: file{rel: rel}, Info: tags.Info{Title: title, Artist: artist, Album: album,
		AlbumArtist: aa, Disc: disc, Track: no, Year: year, DurationMs: 1000}}
}

func titles(x *Index) []string {
	var out []string
	for _, t := range x.Tracks {
		out = append(out, t.Title)
	}
	return out
}

func TestBuild(t *testing.T) {
	entries := []entry{
		song("B/Later/02.flac", "Two", "The Beatles", "Later", "The Beatles", 1, 2, 1969),
		song("B/Later/01.flac", "One", "The Beatles", "Later", "The Beatles", 1, 1, 1969),
		song("B/Early/d2.flac", "Disc Two", "The Beatles", "Early", "the beatles", 2, 1, 1963),
		song("B/Early/d1.flac", "Disc One", "The Beatles", "Early", "The Beatles", 1, 5, 1963),
		song("Abba/Gold/1.mp3", "Dancing", "ABBA", "Gold", "", 0, 1, 1992),
		song("Mix/1.mp3", "M1", "X", "Hits", "", 0, 1, 0),
		song("Mix/2.mp3", "M2", "Y", "Hits", "", 0, 2, 0),
		song("Other/Hits/1.mp3", "H", "Z", "Hits", "", 0, 1, 0), // same title, another folder: its own album
		song("Untagged/Folder Name/a.mp3", "", "", "", "", 0, 0, 0),
	}
	entries[3].HasArt = true
	x := build(entries, map[string]string{"B/Later": "B/Later/cover.jpg"}, nil)

	var albums []string
	for _, a := range x.Albums {
		albums = append(albums, a.Artist+"/"+a.Title)
	}
	// By artist (ABBA; The Beatles as Beatles; Unknown; Various), then year, then title.
	want := []string{"ABBA/Gold", "The Beatles/Early", "The Beatles/Later", "Unknown Artist/Folder Name",
		"Various Artists/Hits", "Z/Hits"}
	if !reflect.DeepEqual(albums, want) {
		t.Fatalf("albums %q", albums)
	}
	if got := titles(x); !reflect.DeepEqual(got, []string{"Dancing", "Disc One", "Disc Two", "One", "Two", "a",
		"M1", "M2", "H"}) {
		t.Fatalf("tracks %q", got)
	}
	early, later := &x.Albums[1], &x.Albums[2]
	if early.Art() != true || early.ArtTrack != 1 || early.Cover != "" || later.Cover != "B/Later/cover.jpg" ||
		x.Albums[0].Art() {
		t.Fatalf("art: %+v %+v", early, later)
	}
	if early.ArtistID != later.ArtistID || len(x.Artists) != 5 || x.Artists[1].Name != "The Beatles" {
		t.Fatalf("artists %+v", x.Artists)
	}
	tr, ok := x.TrackAt("b/later/01.FLAC") // a FAT card's names match in any case
	if !ok || tr.Title != "One" || x.AlbumOf(tr) != later {
		t.Fatal("TrackAt")
	}
	if got, ok := x.Track(tr.ID); !ok || got != tr || len(tr.ID) != 12 || len(later.ID) != 10 {
		t.Fatal("Track")
	}
	// Ids hang on paths and names, not on what else is on the card.
	y := build([]entry{song("B/Later/01.flac", "One", "The Beatles", "Later", "The Beatles", 1, 1, 1969)}, nil, nil)
	if t2, _ := y.TrackAt("B/Later/01.flac"); t2.ID != tr.ID || y.Albums[0].ID != later.ID {
		t.Fatal("ids moved")
	}

	root, _ := x.Folder("")
	if !reflect.DeepEqual(root.Dirs, []string{"Abba", "B", "Mix", "Other", "Untagged"}) {
		t.Fatalf("root %q", root.Dirs)
	}
	if f, _ := x.Folder("B/Early"); len(f.Tracks) != 2 || x.Tracks[f.Tracks[0]].Path != "B/Early/d1.flac" ||
		!f.Art() {
		t.Fatalf("folder %+v", f)
	}

	var lib struct {
		ETag   string
		Albums []struct{ ID string }
		Tracks []struct {
			ID string
			Al int
			P  string
		}
	}
	zr, _ := gzip.NewReader(bytes.NewReader(x.GZ))
	if err := json.NewDecoder(zr).Decode(&lib); err != nil || lib.ETag != x.ETag || len(lib.Tracks) != 9 ||
		lib.Albums[lib.Tracks[3].Al].ID != later.ID {
		t.Fatalf("json %v %+v", err, lib)
	}
	if build(entries, nil, nil).ETag == x.ETag || build(entries, map[string]string{"B/Later": "B/Later/cover.jpg"},
		nil).ETag != x.ETag {
		t.Fatal("etag")
	}
}

func TestPlaylists(t *testing.T) {
	entries := []entry{song("Music/A/1.flac", "One", "", "", "", 0, 0, 0), song("Music/A/2.flac", "Two", "", "", "", 0, 0, 0),
		song("Music/B/3.mp3", "Three", "", "", "", 0, 0, 0)}
	text := "\ufeff#EXTM3U\r\n#EXTINF:1,x\r\nA/2.flac\r\n/mnt/mmc/Music/B/3.mp3\r\n..\\Music\\A\\1.FLAC\r\n" +
		"C:\\Music\\A\\2.flac\r\nhttp://radio/x.mp3\r\n../../outside.mp3\r\nmissing.mp3\r\n"
	x := build(entries, nil, []playlistFile{{"Music/road.m3u8", text}, {"zz.m3u", "/Music/B/3.mp3"}})
	if len(x.Playlists) != 2 || x.Playlists[0].Name != "road" {
		t.Fatalf("%+v", x.Playlists)
	}
	var got []string
	for _, i := range x.Playlists[0].Tracks {
		got = append(got, x.Tracks[i].Title)
	}
	if !reflect.DeepEqual(got, []string{"Two", "Three", "One", "Two"}) {
		t.Fatalf("%q", got)
	}
	if p, ok := x.Playlist(x.Playlists[1].ID); !ok || len(p.Tracks) != 1 {
		t.Fatal("by id")
	}
}

func copyFile(t *testing.T, from, to string) {
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// waitReady runs the library until its scan is ready.
func waitReady(t *testing.T, events chan Progress) {
	t.Helper()
	for {
		select {
		case p := <-events:
			if p.State == Ready {
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no scan")
		}
	}
}

func TestScanAndCache(t *testing.T) {
	card := t.TempDir()
	dir := filepath.Join(card, ".deck")
	os.Mkdir(dir, 0o755)
	td := "../tags/testdata/"
	copyFile(t, td+"song.flac", filepath.Join(card, "Band/Album/01 Song.flac"))
	copyFile(t, td+"song-v23.mp3", filepath.Join(card, "Band/Album/02 Song.mp3"))
	copyFile(t, td+"song.ogg", filepath.Join(card, ".hidden/x.ogg"))
	copyFile(t, td+"song.ogg", filepath.Join(card, "LOST.DIR/x.ogg"))
	copyFile(t, td+"song.ogg", filepath.Join(card, "_explaylist_data/x.ogg"))
	os.WriteFile(filepath.Join(card, "_explaylist_data/fav.m3u"), []byte("/mnt/mmc/Band/Album/02 Song.mp3\n"), 0o644)
	os.WriteFile(filepath.Join(card, "Band/Album/Folder.JPG"), []byte("x"), 0o644)

	events := make(chan Progress, 100)
	var l *Library
	l = New(card, filepath.Join(dir, "library.cache"), func() { events <- l.Progress() })
	stop := make(chan struct{})
	go l.Run(stop)
	defer close(stop)
	waitReady(t, events)
	x := l.Index()
	if len(x.Tracks) != 2 || len(x.Albums) != 1 || x.Albums[0].Cover != "Band/Album/Folder.JPG" ||
		len(x.Playlists) != 1 || len(x.Playlists[0].Tracks) != 1 {
		t.Fatalf("%+v %+v %+v", x.Tracks, x.Albums, x.Playlists)
	}

	// Change a song's contents but not its size and time: a rescan keeps what the cache read.
	p := filepath.Join(card, "Band/Album/01 Song.flac")
	info, _ := os.Stat(p)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, bytes.ReplaceAll(b, []byte("title=Song"), []byte("title=Sang")), 0o644)
	os.Chtimes(p, info.ModTime(), info.ModTime())
	l.Rescan()
	waitReady(t, events)
	if tr, _ := l.Index().TrackAt("Band/Album/01 Song.flac"); tr.Title != "Song" {
		t.Fatalf("read again: %q", tr.Title)
	}
	// A new time reads it again.
	os.Chtimes(p, time.Now(), time.Now())
	l.Rescan()
	waitReady(t, events)
	if tr, _ := l.Index().TrackAt("Band/Album/01 Song.flac"); tr.Title != "Sang" {
		t.Fatalf("not read again: %q", tr.Title)
	}

	// The cache serves the same index at the next start.
	snap, err := readCache(filepath.Join(dir, "library.cache"))
	if err != nil || build(snap.entries, snap.covers, snap.playlists).ETag != l.Index().ETag {
		t.Fatalf("cache: %v", err)
	}

	// The card away (its app folder gone): the index stays.
	os.RemoveAll(dir)
	l.Rescan()
	for p := range events {
		if p.State == None {
			break
		}
	}
	if len(l.Index().Tracks) != 2 {
		t.Fatal("index dropped")
	}
}

func TestCacheCorrupt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c")
	writeCache(p, snapshot{entries: []entry{song("a.mp3", "A", "", "", "", 0, 0, 0)}})
	b, _ := os.ReadFile(p)
	var raw bytes.Buffer
	zr, _ := gzip.NewReader(bytes.NewReader(b))
	io.Copy(&raw, zr)
	for n := 0; n < raw.Len(); n++ {
		var z bytes.Buffer
		zw := gzip.NewWriter(&z)
		zw.Write(raw.Bytes()[:n])
		zw.Close()
		os.WriteFile(p, z.Bytes(), 0o644)
		if _, err := readCache(p); err == nil {
			t.Fatalf("cut at %d read", n)
		}
	}
}

func TestSortKey(t *testing.T) {
	for in, want := range map[string]string{"The Beatles": "beatles", "  THE  WHO": "who", "Theatre": "theatre",
		"The": "the"} {
		if got := sortKey(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
