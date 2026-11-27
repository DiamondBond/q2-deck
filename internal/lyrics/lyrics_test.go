// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package lyrics

import (
	"reflect"
	"testing"
)

func TestSynced(t *testing.T) {
	l := Parse("\ufeff[ar:Someone]\r\n[offset:+500]\r\n[00:12.30][01:02.5]Chorus\r\n[00:01.00]First\r\n[00:05]  \r\nnot timed\r\n")
	want := []Line{{500, "First"}, {4500, ""}, {11800, "Chorus"}, {62000, "Chorus"}}
	if l == nil || !l.Synced || !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("%+v", l)
	}
	if l := Parse("[offset:-250]\n[00:00.10]a\n[00:00.123]b"); l.Lines[0].Ms != 350 || l.Lines[1].Ms != 373 {
		t.Fatalf("%+v", l)
	}
}

func TestUnsynced(t *testing.T) {
	l := Parse("\n\nOne\n\nTwo [x]\n\n")
	want := []Line{{0, "One"}, {0, ""}, {0, "Two [x]"}}
	if l == nil || l.Synced || !reflect.DeepEqual(l.Lines, want) {
		t.Fatalf("%+v", l)
	}
	if Parse(" \n\r\n") != nil || Parse("[ti:Only tags]") != nil {
		t.Fatal("lyrics from nothing")
	}
}

func TestStamp(t *testing.T) {
	for in, want := range map[string]int{"01:02.03": 62030, "1:02": 62000, "00:00.5": 500, "10:00:25": 600250} {
		if got, ok := stamp(in); !ok || got != want {
			t.Errorf("%q: %d %v", in, got, ok)
		}
	}
	for _, in := range []string{"ar:x", "1:234", "a:00", ":00", "00:00.1234"} {
		if _, ok := stamp(in); ok {
			t.Errorf("%q taken", in)
		}
	}
}
