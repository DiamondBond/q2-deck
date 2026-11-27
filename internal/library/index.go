// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"hash/fnv"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Track is a song in the library.
type Track struct {
	ID                                       string
	Path                                     string // from the card's root, '/'-separated
	Title, Artist, Album, AlbumArtist, Genre string
	No, Disc, Year                           int
	Ms                                       int
	Codec                                    string
	SampleRate, Bits, Channels, Kbps         int
	HasArt                                   bool // an embedded picture
	AlbumIndex                               int  // in Index.Albums
}

// Album is songs that share an album artist and title (or, untagged, a folder).
type Album struct {
	ID, Title, Artist, ArtistID string
	Year                        int
	Genre                       string
	Cover                       string // the folder's picture, a path from the card's root; "" for none
	ArtTrack                    int    // the first of its songs with a picture of its own, -1 for none
	Tracks                      []int  // in Index.Tracks, in order
}

// Art is whether the album has a picture.
func (a *Album) Art() bool { return a.Cover != "" || a.ArtTrack >= 0 }

// Artist is an album artist.
type Artist struct {
	ID, Name string
}

// Folder is a folder on the card that holds songs, or folders that do.
type Folder struct {
	Path     string
	Dirs     []string // its subfolders' paths, by name
	Tracks   []int    // its own songs, by file name
	Cover    string   // its picture, "" for none
	ArtTrack int      // the first of its own songs with a picture, -1 for none
}

// Art is whether the folder has a picture.
func (f *Folder) Art() bool { return f.Cover != "" || f.ArtTrack >= 0 }

// Playlist is an .m3u or .m3u8 on the card, its songs those of the library it names.
type Playlist struct {
	ID, Name, Path string
	Tracks         []int
}

// Index is a library, built whole and then never changed: a rescan builds another.
type Index struct {
	Tracks    []Track
	Albums    []Album
	Artists   []Artist
	Playlists []Playlist

	ETag string // changes with what /api/library serves
	GZ   []byte // /api/library's JSON, gzipped

	byID       map[string]int
	byPath     map[string]int
	byFold     map[string]int // by lower-case path, as a FAT card matches names
	albumByID  map[string]int
	playlistBy map[string]int
	folders    map[string]*Folder
}

// Track is the song with id.
func (x *Index) Track(id string) (*Track, bool) {
	i, ok := x.byID[id]
	if !ok {
		return nil, false
	}
	return &x.Tracks[i], true
}

// TrackAt is the song at rel, a path from the card's root; a different case matches too.
func (x *Index) TrackAt(rel string) (*Track, bool) {
	i, ok := x.byPath[rel]
	if !ok {
		i, ok = x.byFold[strings.ToLower(rel)]
	}
	if !ok {
		return nil, false
	}
	return &x.Tracks[i], true
}

// Album is the album with id.
func (x *Index) Album(id string) (*Album, bool) {
	i, ok := x.albumByID[id]
	if !ok {
		return nil, false
	}
	return &x.Albums[i], true
}

// AlbumOf is t's album.
func (x *Index) AlbumOf(t *Track) *Album { return &x.Albums[t.AlbumIndex] }

// Folder is the folder at rel ("" the root), when it holds songs.
func (x *Index) Folder(rel string) (*Folder, bool) {
	f, ok := x.folders[rel]
	return f, ok
}

// Playlist is the playlist with id.
func (x *Index) Playlist(id string) (*Playlist, bool) {
	i, ok := x.playlistBy[id]
	if !ok {
		return nil, false
	}
	return &x.Playlists[i], true
}

// sortKey is s as lists order it: case folded, a leading "The " ignored.
func sortKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "the ") && len(s) > 4 {
		s = strings.TrimSpace(s[4:])
	}
	return s
}

// norm is s as names are matched: case folded, runs of spaces as one.
func norm(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// ids hands out short hex ids, hashes of a key, each distinct: a collision hashes again.
type ids struct {
	n    int // hex digits
	used map[string]bool
}

func newIDs(n int) *ids { return &ids{n: n, used: map[string]bool{}} }

func (g *ids) id(key string) string {
	for i := 0; ; i++ {
		h := fnv.New64a()
		h.Write([]byte(key))
		if i > 0 {
			h.Write([]byte("\x00" + strconv.Itoa(i)))
		}
		s := strconv.FormatUint(h.Sum64()|1<<63, 16)[1 : 1+g.n] // past the high bit, so always n digits
		if !g.used[s] {
			g.used[s] = true
			return s
		}
	}
}

const (
	variousArtists = "Various Artists"
	unknownArtist  = "Unknown Artist"
)

// build makes an index of the songs read, the folders' pictures and the playlists' text.
func build(entries []entry, covers map[string]string, playlists []playlistFile) *Index {
	x := &Index{}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	trackIDs := newIDs(12)
	x.Tracks = make([]Track, len(entries))
	for i, e := range entries {
		t := &x.Tracks[i]
		*t = Track{ID: trackIDs.id(e.rel), Path: e.rel, Title: e.Title, Artist: e.Artist, Album: e.Album,
			AlbumArtist: e.AlbumArtist, Genre: e.Genre, No: e.Track, Disc: e.Disc, Year: e.Year, Ms: e.DurationMs,
			Codec: e.Codec, SampleRate: e.SampleRate, Bits: e.Bits, Channels: e.Channels, Kbps: e.Kbps, HasArt: e.HasArt}
		if t.Title == "" {
			base := path.Base(e.rel)
			t.Title = strings.TrimSuffix(base, path.Ext(base))
		}
	}
	x.groupAlbums(covers)
	x.sortAll()
	x.index()
	x.buildFolders(covers)
	x.readPlaylists(playlists)
	x.encode()
	return x
}

// groupAlbums puts each song in an album: by album artist and title; by title and folder when there
// is no album artist (a compilation's songs then stay together); by folder when untagged.
func (x *Index) groupAlbums(covers map[string]string) {
	byKey := map[string]int{}
	var keys []string
	for i := range x.Tracks {
		t := &x.Tracks[i]
		dir := path.Dir(t.Path)
		var key string
		switch {
		case t.Album != "" && t.AlbumArtist != "":
			key = norm(t.AlbumArtist) + "\x00" + norm(t.Album)
		case t.Album != "":
			key = "\x01" + norm(t.Album) + "\x00" + dir
		default:
			key = "\x02" + dir
		}
		a, ok := byKey[key]
		if !ok {
			a = len(x.Albums)
			byKey[key] = a
			keys = append(keys, key)
			title := t.Album
			if title == "" {
				title = path.Base(dir)
				if dir == "." {
					title = "Unknown Album"
				}
			}
			x.Albums = append(x.Albums, Album{Title: title, ArtTrack: -1})
		}
		t.AlbumIndex = a
		x.Albums[a].Tracks = append(x.Albums[a].Tracks, i)
	}
	albumIDs := newIDs(10)
	for a := range x.Albums {
		al := &x.Albums[a]
		al.ID = albumIDs.id(keys[a])
		var artist string
		mixed := false
		for _, i := range al.Tracks {
			t := &x.Tracks[i]
			name := t.AlbumArtist
			if name == "" {
				name = t.Artist
			}
			if name != "" && artist != "" && norm(name) != norm(artist) {
				mixed = true
			}
			if artist == "" {
				artist = name
			}
			if t.Year > 0 && (al.Year == 0 || t.Year < al.Year) {
				al.Year = t.Year
			}
			if al.Genre == "" {
				al.Genre = t.Genre
			}
			if al.Cover == "" {
				al.Cover = covers[dirOf(t.Path)]
			}
		}
		switch {
		case mixed:
			artist = variousArtists
		case artist == "":
			artist = unknownArtist
		}
		al.Artist = artist
	}
}

// dirOf is rel's folder, "" for the root.
func dirOf(rel string) string {
	if d := path.Dir(rel); d != "." {
		return d
	}
	return ""
}

// sortAll orders albums by artist, year and title, and songs by album, disc and number, then gives
// each album its artist's id and its songs in order.
func (x *Index) sortAll() {
	order := make([]int, len(x.Albums))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := &x.Albums[order[i]], &x.Albums[order[j]]
		if ka, kb := sortKey(a.Artist), sortKey(b.Artist); ka != kb {
			return ka < kb
		}
		if a.Year != b.Year {
			return a.Year < b.Year
		}
		return sortKey(a.Title) < sortKey(b.Title)
	})
	rank := make([]int, len(order))
	albums := make([]Album, len(order))
	for newI, oldI := range order {
		rank[oldI] = newI
		albums[newI] = x.Albums[oldI]
	}
	x.Albums = albums
	for i := range x.Tracks {
		x.Tracks[i].AlbumIndex = rank[x.Tracks[i].AlbumIndex]
	}
	sort.SliceStable(x.Tracks, func(i, j int) bool {
		a, b := &x.Tracks[i], &x.Tracks[j]
		if a.AlbumIndex != b.AlbumIndex {
			return a.AlbumIndex < b.AlbumIndex
		}
		if a.Disc != b.Disc {
			return a.Disc < b.Disc
		}
		if a.No != b.No {
			return a.No < b.No
		}
		return strings.ToLower(a.Path) < strings.ToLower(b.Path)
	})
	artistIDs := newIDs(10)
	artistBy := map[string]int{}
	for a := range x.Albums {
		al := &x.Albums[a]
		al.Tracks = al.Tracks[:0]
		k := norm(al.Artist)
		i, ok := artistBy[k]
		if !ok {
			i = len(x.Artists)
			artistBy[k] = i
			x.Artists = append(x.Artists, Artist{ID: artistIDs.id(k), Name: al.Artist})
		}
		al.ArtistID = x.Artists[i].ID
	}
	for i := range x.Tracks {
		t := &x.Tracks[i]
		al := &x.Albums[t.AlbumIndex]
		al.Tracks = append(al.Tracks, i)
		if al.ArtTrack < 0 && t.HasArt {
			al.ArtTrack = i
		}
	}
	sort.SliceStable(x.Artists, func(i, j int) bool { return sortKey(x.Artists[i].Name) < sortKey(x.Artists[j].Name) })
}

func (x *Index) index() {
	x.byID = make(map[string]int, len(x.Tracks))
	x.byPath = make(map[string]int, len(x.Tracks))
	x.byFold = make(map[string]int, len(x.Tracks))
	for i := range x.Tracks {
		t := &x.Tracks[i]
		x.byID[t.ID] = i
		x.byPath[t.Path] = i
		x.byFold[strings.ToLower(t.Path)] = i
	}
	x.albumByID = make(map[string]int, len(x.Albums))
	for i := range x.Albums {
		x.albumByID[x.Albums[i].ID] = i
	}
}

// buildFolders makes the folder tree of the songs' folders and every folder above them.
func (x *Index) buildFolders(covers map[string]string) {
	x.folders = map[string]*Folder{}
	var get func(rel string) *Folder
	get = func(rel string) *Folder {
		if f, ok := x.folders[rel]; ok {
			return f
		}
		f := &Folder{Path: rel, Cover: covers[rel], ArtTrack: -1}
		x.folders[rel] = f
		if rel != "" {
			parent := get(dirOf(rel))
			parent.Dirs = append(parent.Dirs, rel)
		}
		return f
	}
	get("")
	for i := range x.Tracks {
		f := get(dirOf(x.Tracks[i].Path))
		f.Tracks = append(f.Tracks, i)
	}
	for _, f := range x.folders {
		sort.Slice(f.Dirs, func(i, j int) bool { return strings.ToLower(f.Dirs[i]) < strings.ToLower(f.Dirs[j]) })
		sort.Slice(f.Tracks, func(i, j int) bool {
			return strings.ToLower(x.Tracks[f.Tracks[i]].Path) < strings.ToLower(x.Tracks[f.Tracks[j]].Path)
		})
		for _, i := range f.Tracks {
			if x.Tracks[i].HasArt {
				f.ArtTrack = i
				break
			}
		}
	}
}
