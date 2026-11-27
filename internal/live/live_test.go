// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package live

import (
	"reflect"
	"testing"
)

func TestSince(t *testing.T) {
	h := New("a", "b", "c")
	v1 := h.Set(map[string]any{"c": 3, "a": 1, "b": 2})
	if v1 != h.base+1 {
		t.Fatal(v1)
	}
	if v := h.Set(map[string]any{"a": 1}); v != v1 {
		t.Fatal("an unchanged value bumped the version")
	}
	v2 := h.Set(map[string]any{"b": 20, "c": 30})
	v3 := h.Set(map[string]any{"c": 300})
	if v2 != v1+1 || v3 != v2+1 {
		t.Fatal(v2, v3)
	}
	vals, keys, now, full := h.Since(v1)
	if full || now != v3 || !reflect.DeepEqual(keys, []string{"b", "c"}) || string(vals["c"]) != "300" {
		t.Fatalf("%v %v %v", keys, now, full)
	}
	if _, keys, _, _ := h.Since(v3); len(keys) != 0 {
		t.Fatal(keys)
	}
	// 0, an id before this run's versions or after them: the whole state, in order.
	for _, v := range []uint64{0, h.base - 5, v3 + 1} {
		if _, keys, _, full := h.Since(v); !full || !reflect.DeepEqual(keys, []string{"a", "b", "c"}) {
			t.Fatalf("%d: %v %v", v, keys, full)
		}
	}
}

func TestWatch(t *testing.T) {
	h := New()
	ch, stop := h.Watch()
	h.Set(map[string]any{"x": 1})
	h.Set(map[string]any{"x": 2}) // dropped: one wake already waits
	<-ch
	select {
	case <-ch:
		t.Fatal("two wakes")
	default:
	}
	h.SetExtra("library", map[string]int{"n": 1})
	<-ch
	extra, v := h.Extra()
	if v != 1 || string(extra["library"]) != `{"n":1}` {
		t.Fatal(extra, v)
	}
	h.SetExtra("library", map[string]int{"n": 1})
	if _, v := h.Extra(); v != 1 {
		t.Fatal("same value counted")
	}
	stop()
	if h.Watchers() != 0 {
		t.Fatal("still watching")
	}
}
