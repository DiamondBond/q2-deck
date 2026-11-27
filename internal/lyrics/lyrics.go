// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package lyrics reads lyrics as LRC: lines led by one or more [mm:ss.xx] stamps, an [offset:ms]
// tag moving them all, other [tag:value] lines ignored. Text without stamps is unsynced lyrics.
package lyrics

import (
	"sort"
	"strings"
)

// Line is one line of lyrics and, when synced, the ms it starts at.
type Line struct {
	Ms   int    `json:"ms"`
	Text string `json:"text"`
}

// Lyrics are a song's lines, in time order when Synced.
type Lyrics struct {
	Synced bool   `json:"synced"`
	Lines  []Line `json:"lines"`
}

// Parse reads text as LRC; text with no timed line is unsynced, one Line per line, blank lines at
// either end left out. It is nil for text with no lines at all.
func Parse(text string) *Lyrics {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var synced []Line
	var plain []string
	offset := 0
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		stamps, rest := stampsOf(line)
		if len(stamps) > 0 {
			for _, ms := range stamps {
				synced = append(synced, Line{Ms: ms, Text: strings.TrimSpace(rest)})
			}
			continue
		}
		if k, v, ok := tagOf(line); ok {
			if k == "offset" {
				offset = signed(v)
			}
			continue
		}
		plain = append(plain, line)
	}
	if len(synced) > 0 {
		for i := range synced {
			// A positive offset shows the lines sooner.
			if synced[i].Ms -= offset; synced[i].Ms < 0 {
				synced[i].Ms = 0
			}
		}
		sort.SliceStable(synced, func(i, j int) bool { return synced[i].Ms < synced[j].Ms })
		return &Lyrics{Synced: true, Lines: synced}
	}
	for len(plain) > 0 && plain[0] == "" {
		plain = plain[1:]
	}
	for len(plain) > 0 && plain[len(plain)-1] == "" {
		plain = plain[:len(plain)-1]
	}
	if len(plain) == 0 {
		return nil
	}
	l := &Lyrics{Lines: make([]Line, len(plain))}
	for i, t := range plain {
		l.Lines[i].Text = t
	}
	return l
}

// stampsOf reads the [mm:ss], [mm:ss.x], [mm:ss.xx] or [mm:ss.xxx] stamps leading line, as ms, and the
// text after them.
func stampsOf(line string) ([]int, string) {
	var out []int
	for strings.HasPrefix(line, "[") {
		end := strings.IndexByte(line, ']')
		if end < 0 {
			break
		}
		ms, ok := stamp(line[1:end])
		if !ok {
			break
		}
		out = append(out, ms)
		line = line[end+1:]
	}
	return out, line
}

// stamp reads "mm:ss.xx" (a colon or a dot before the fraction) as ms.
func stamp(s string) (int, bool) {
	colon := strings.IndexByte(s, ':')
	if colon < 1 {
		return 0, false
	}
	min, ok := digits(s[:colon])
	if !ok {
		return 0, false
	}
	s = s[colon+1:]
	frac := ""
	if i := strings.IndexAny(s, ".:"); i >= 0 {
		s, frac = s[:i], s[i+1:]
	}
	sec, ok := digits(s)
	if !ok || len(s) > 2 {
		return 0, false
	}
	ms := 0
	if frac != "" {
		f, ok := digits(frac)
		if !ok || len(frac) > 3 {
			return 0, false
		}
		for n := len(frac); n < 3; n++ {
			f *= 10
		}
		ms = f
	}
	return (min*60+sec)*1000 + ms, true
}

func digits(s string) (int, bool) {
	if s == "" || len(s) > 6 {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// tagOf reads an ID tag line, [key:value].
func tagOf(line string) (key, value string, ok bool) {
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", "", false
	}
	k, v, ok := strings.Cut(line[1:len(line)-1], ":")
	if !ok {
		return "", "", false
	}
	for _, c := range k {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return "", "", false
		}
	}
	return strings.ToLower(k), strings.TrimSpace(v), true
}

func signed(s string) int {
	neg := strings.HasPrefix(s, "-")
	n, _ := digits(strings.TrimLeft(s, "+-"))
	if neg {
		return -n
	}
	return n
}
