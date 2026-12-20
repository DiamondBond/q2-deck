// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package ble

import (
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestSession(t *testing.T) {
	var reads, commands int
	r := New("Deck", func(msg string) []byte {
		reads++
		return []byte("now playing " + msg)
	}, func(line string) string {
		commands++
		return "refused"
	})
	r.Toggle()
	s := &session{remote: r, ctx: r.ctx}
	s.ready()
	code := "code " + s.code
	if _, ok := s.read("phone", 0); ok || reads != 0 || s.write("phone", "next") || s.write("", code) {
		t.Fatal("access before sign-in")
	}
	if !s.write("phone", code) || s.code != "" || commands != 0 {
		t.Fatal("code not taken")
	}
	if _, ok := s.read("other", 0); ok || s.write("other", code) || s.write("other", "bye") || s.write("other", "next") {
		t.Fatal("second phone took over")
	}
	s.disconnected("other")
	if !s.write("phone", "next") || commands != 1 {
		t.Fatal("other phone's disconnect affected the first")
	}
	if b, ok := s.read("phone", 0); !ok || string(b) != "now playing refused" {
		t.Fatalf("first read: %q", b)
	}
	if b, ok := s.read("phone", 12); !ok || string(b) != "refused" || reads != 1 {
		t.Fatalf("read offset: %q", b)
	}
	if _, ok := s.read("phone", 20); ok {
		t.Fatal("past the end")
	}
	if b, ok := s.read("phone", 0); !ok || string(b) != "now playing " || reads != 2 {
		t.Fatalf("next read: %q", b)
	}
	s.disconnected("phone")
	if _, ok := s.read("phone", 1); ok || s.write("phone", "play") || s.code == "" {
		t.Fatal("session survived a disconnect")
	}
	if !s.write("phone", "code "+s.code) || !s.write("phone", "bye") || s.peer != "" {
		t.Fatal("manual disconnect")
	}
	s.write("phone", "code "+s.code)
	s.last = time.Now().Add(-3 * time.Minute)
	if s.write("phone", "next") || commands != 1 {
		t.Fatal("old session active")
	}
	s.write("phone", "code "+s.code)
	r.Toggle()
	if _, ok := s.read("phone", 0); ok || s.write("phone", "next") {
		t.Fatal("access after Off")
	}
}

func TestCharacteristic(t *testing.T) {
	r := New("Deck", nil, nil)
	r.Toggle()
	s := &session{remote: r, ctx: r.ctx}
	s.ready()
	c := characteristic{":1.1", s}
	device := dbus.MakeVariant(dbus.ObjectPath(adapter + "/dev_00_11_22_33_44_55"))
	code := []byte("code " + s.code)
	for _, opts := range []fields{
		nil, {"device": dbus.MakeVariant("bad")},
		{"device": device, "offset": dbus.MakeVariant(uint16(1))},
		{"device": device, "prepare-authorize": dbus.MakeVariant(true)},
	} {
		if c.WriteValue(c.owner, code, opts) == nil {
			t.Fatalf("accepted %v", opts)
		}
	}
	opts := fields{"device": device, "offset": dbus.MakeVariant(uint16(0))}
	if c.WriteValue(":1.2", code, opts) == nil || c.WriteValue(c.owner, []byte(strings.Repeat("a", 21)), opts) == nil {
		t.Fatal("accepted another sender or a long write")
	}
	for i := 0; i < 10; i++ {
		if c.WriteValue(c.owner, []byte("code wrong"), opts) == nil {
			t.Fatal("accepted wrong code")
		}
	}
	if c.WriteValue(c.owner, code, opts) == nil {
		t.Fatal("no cooldown")
	}
	s.locked = time.Now().Add(-time.Second)
	if err := c.WriteValue(c.owner, code, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReadValue(":1.2", opts); err == nil {
		t.Fatal("read by another sender")
	}
}
