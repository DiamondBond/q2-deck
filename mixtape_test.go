// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeMixtape puts a Mixtape on a's card: q2app (with mix=1 when verb) and a binary, a shell
// script that notes its arguments in .mixtape/args and answers as Mixtape's mix verb does (script,
// with d its folder on the card: it runs from a copy).
func fakeMixtape(t *testing.T, a *app, verb bool, script string) string {
	t.Helper()
	dir := filepath.Join(a.opts.card, ".mixtape")
	os.MkdirAll(dir, 0o755)
	q2app := "name=Mixtape\nrow=library\n"
	if verb {
		q2app += "mix=1\r\n"
	}
	os.WriteFile(filepath.Join(dir, "q2app"), []byte(q2app), 0o644)
	os.WriteFile(filepath.Join(dir, "q2-mixtape"), []byte("#!/bin/sh\nd='"+dir+"'\necho \"$*\" >> \"$d/args\"\n"+script), 0o755)
	return filepath.Join(dir, "args")
}

const fakeVerb = `case "$*" in
mix) echo '{"today":null,"recent":[],"lastfm":false,"listenbrainz":false,"heard":0,"songs":3}' ;;
*" save "*) mkdir -p "$d/../_explaylist_data"
    printf '\357\273\277/mnt/mmc/Other/x.ogg\n' > "$d/../_explaylist_data/Other Mixtape 2026-11-29.m3u"
    echo '{"saved":true,"said":"Saved"}' ;;
*) echo '{"key":"album 0000abcd","name":"Album and friends","said":"","songs":[{"id":1,"path":"/mnt/mmc/Band/Album/01 Song.flac","title":"Song","artist":"Band","sec":3},{"id":9,"path":"/mnt/mmc/Gone.flac","title":"Gone","artist":"","sec":0}]}' ;;
esac
`

func TestMixes(t *testing.T) {
	a, h := testApp(t, false)
	c := signedIn(a)
	// a playlist Mixtape saved, there before Deck read the card
	pl := filepath.Join(a.opts.card, "_explaylist_data", "Band Mixtape 2026-11-28.m3u")
	os.MkdirAll(filepath.Dir(pl), 0o755)
	os.WriteFile(pl, []byte("\ufeff/mnt/mmc/Band/Album/01 Song.flac\n/mnt/mmc/Band/Album/02 Song.mp3\n"), 0o644)
	a.lib.Rescan()
	waitFor(t, func() bool {
		return strings.Contains(do(h, "GET", "/api/playlists", "", c, false).Body.String(), "Band Mixtape")
	})
	unchanged := []string{"/api/playlists", "/api/info", "/api/library", "/api/queue"}
	var pid string
	var lists struct{ Playlists []struct{ ID string } }
	json.Unmarshal(do(h, "GET", "/api/playlists", "", c, false).Body.Bytes(), &lists)
	pid = lists.Playlists[0].ID
	unchanged = append(unchanged, "/api/playlists/"+pid)
	before := map[string]string{}
	for _, u := range unchanged {
		before[u] = do(h, "GET", u, "", c, false).Body.String()
	}

	// none, or one too old for the verb: no Mixes, and the verb never run
	if rw := do(h, "HEAD", "/api/mixes", "", c, false); rw.Code != 404 {
		t.Fatalf("no Mixtape: %d", rw.Code)
	}
	if rw := do(h, "POST", "/api/mix", `{"key":"deep"}`, c, true); rw.Code != 404 {
		t.Fatalf("no Mixtape, a mix: %d", rw.Code)
	}
	args := fakeMixtape(t, a, false, fakeVerb)
	if rw := do(h, "GET", "/api/mixes", "", c, false); rw.Code != 404 {
		t.Fatalf("an old Mixtape: %d", rw.Code)
	}
	if _, err := os.Stat(args); err == nil {
		t.Fatal("an old Mixtape was run")
	}

	fakeMixtape(t, a, true, fakeVerb)
	old := a.lib.Index() // the card read again, Mixtape on it
	a.lib.Rescan()
	waitFor(t, func() bool { return a.lib.Index() != old })
	for _, u := range unchanged { // Deck's own answers are as they were without it
		if got := do(h, "GET", u, "", c, false).Body.String(); got != before[u] {
			t.Fatalf("%s changed with Mixtape: %s, was %s", u, got, before[u])
		}
	}
	if rw := do(h, "HEAD", "/api/mixes", "", c, false); rw.Code != 200 {
		t.Fatalf("HEAD: %d", rw.Code)
	}
	if rw := do(h, "GET", "/api/mixes", "", c, false); rw.Code != 200 || !strings.Contains(rw.Body.String(), `"songs":3`) {
		t.Fatalf("menu: %d %s", rw.Code, rw.Body)
	}
	x := a.lib.Index()
	song, _ := x.TrackAt("Band/Album/01 Song.flac")
	rw := do(h, "POST", "/api/mix", `{"key":"album","track":"`+song.ID+`"}`, c, true)
	var mix struct {
		Key   string
		Songs []struct {
			ID    int
			Track *string
		}
	}
	if json.Unmarshal(rw.Body.Bytes(), &mix); rw.Code != 200 || mix.Key != "album 0000abcd" || len(mix.Songs) != 2 ||
		mix.Songs[0].Track == nil || *mix.Songs[0].Track != song.ID || mix.Songs[1].Track != nil {
		t.Fatalf("album mix: %d %s", rw.Code, rw.Body)
	}
	for _, bad := range []string{`{"key":"bogus"}`, `{"key":"deep; reboot"}`, `{"key":"album","track":"nope"}`,
		`{"key":"recent 0","op":"reroll","ids":[1]}`, `{"key":"deep","op":"reroll"}`, `{"key":"deep","op":"play","ids":[1]}`,
		`{"key":"album","track":"` + song.ID + `","op":"save","ids":[1]}`} {
		if rw := do(h, "POST", "/api/mix", bad, c, true); rw.Code != 400 && rw.Code != 404 {
			t.Fatalf("%s: %d", bad, rw.Code)
		}
	}
	if rw := do(h, "POST", "/api/mix", `{"key":"album 0000abcd","op":"reroll","ids":[1,9]}`, c, true); rw.Code != 200 {
		t.Fatalf("reroll: %d %s", rw.Code, rw.Body)
	}
	if rw := do(h, "POST", "/api/mix", `{"key":"album 0000abcd","op":"save","ids":[1,9]}`, c, true); rw.Code != 200 ||
		!strings.Contains(rw.Body.String(), "Saved") {
		t.Fatalf("save: %d %s", rw.Code, rw.Body)
	}
	b, _ := os.ReadFile(args)
	if want := "mix\nmix album /mnt/mmc/Band/Album/01 Song.flac\nmix album 0000abcd reroll 1 9\nmix album 0000abcd save 1 9\n"; string(b) != want {
		t.Fatalf("the verb was asked %q", b)
	}
	// the saved mix, read again: a playlist like any other
	waitFor(t, func() bool {
		return strings.Contains(do(h, "GET", "/api/playlists", "", c, false).Body.String(), "Other Mixtape 2026-11-29")
	})

	fakeMixtape(t, a, true, "echo 'not JSON'\n")
	if rw := do(h, "POST", "/api/mix", `{"key":"deep"}`, c, true); rw.Code != 502 {
		t.Fatalf("junk: %d", rw.Code)
	}
	mixWait = 200 * time.Millisecond
	defer func() { mixWait = time.Minute }()
	fakeMixtape(t, a, true, "sleep 3; echo '{}'\n")
	start := time.Now()
	if rw := do(h, "POST", "/api/mix", `{"key":"deep"}`, c, true); rw.Code != 502 || time.Since(start) > 2*time.Second {
		t.Fatalf("too slow: %d after %v", rw.Code, time.Since(start))
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never came")
		}
	}
}

func TestMixesSim(t *testing.T) {
	a, h := testApp(t, true)
	c := signedIn(a)
	if rw := do(h, "GET", "/api/mixes", "", c, false); rw.Code != 200 || !strings.Contains(rw.Body.String(), `"today"`) {
		t.Fatalf("menu: %d %s", rw.Code, rw.Body)
	}
	var mix struct {
		Key, Name string
		Songs     []struct {
			ID    int
			Track *string
		}
	}
	rw := do(h, "POST", "/api/mix", `{"key":"deep"}`, c, true)
	if json.Unmarshal(rw.Body.Bytes(), &mix); mix.Name != "Deep Cuts" || len(mix.Songs) != 3 || mix.Songs[0].Track == nil {
		t.Fatalf("deep: %s", rw.Body)
	}
	if rw := do(h, "GET", "/api/mixes", "", c, false); !strings.Contains(rw.Body.String(), `"key":"recent 0"`) {
		t.Fatalf("recent: %s", rw.Body)
	}
	rw = do(h, "POST", "/api/mix", `{"key":"deep","op":"save","ids":[`+itoa(mix.Songs[0].ID)+`]}`, c, true)
	if !strings.Contains(rw.Body.String(), "Deep Cuts Mixtape ") {
		t.Fatalf("save: %s", rw.Body)
	}
	waitFor(t, func() bool {
		return strings.Contains(do(h, "GET", "/api/playlists", "", c, false).Body.String(), "Deep Cuts Mixtape")
	})
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestMovedMixtape(t *testing.T) {
	a, _ := testApp(t, false)
	t.Setenv("Q2_APP_DIR", a.opts.dir)
	dir := filepath.Join(a.opts.card, ".q2", "apps", "mixtape")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "q2-mixtape"), []byte("#!/bin/sh\nprintf %s \"$Q2_APP_DIR\"\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "q2app"), []byte("mix=1\nrelocatable=1\r\n"), 0o644)
	if !a.hasMixtape() {
		t.Fatal("missing relocated Mixtape")
	}
	if got, err := a.runMix(context.Background(), nil); err != nil || string(got) != dir {
		t.Fatalf("Mixtape directory %q, %v", got, err)
	}
}
