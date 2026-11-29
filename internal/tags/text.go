// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package tags

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// latin1 is ISO-8859-1 bytes as UTF-8.
func latin1(b []byte) string {
	ascii := true
	for _, c := range b {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// utf16Text is UTF-16 as UTF-8: little-endian unless a byte order mark says otherwise, or be.
func utf16Text(b []byte, be bool) string {
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFF && b[1] == 0xFE:
			b, be = b[2:], false
		case b[0] == 0xFE && b[1] == 0xFF:
			b, be = b[2:], true
		}
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		if be {
			u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		} else {
			u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
		}
	}
	return string(utf16.Decode(u))
}

// utf8Text is b as UTF-8, read as Latin-1 when it isn't valid UTF-8 (a tagger that wrote its own
// code page where UTF-8 was promised).
func utf8Text(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return latin1(b)
}

// ID3's text encodings.
const (
	encLatin1  = 0
	encUTF16   = 1
	encUTF16BE = 2
	encUTF8    = 3
)

// id3Text decodes b in ID3 encoding enc, its NUL-separated values (ID3v2.4's multiple values) as a
// list, empty ones left out.
func id3Text(enc byte, b []byte) []string {
	var parts [][]byte
	if enc == encUTF16 || enc == encUTF16BE {
		start := 0
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				parts = append(parts, b[start:i])
				start = i + 2
			}
		}
		parts = append(parts, b[start:])
	} else {
		for _, p := range splitByte(b, 0) {
			parts = append(parts, p)
		}
	}
	var out []string
	for _, p := range parts {
		var s string
		switch enc {
		case encLatin1:
			s = latin1(p)
		case encUTF16:
			s = utf16Text(p, false)
		case encUTF16BE:
			s = utf16Text(p, true)
		default:
			s = utf8Text(p)
		}
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// cutText splits b after its first NUL-terminated string in encoding enc: the string's bytes and
// what follows the terminator (all of b and nil when there is none).
func cutText(enc byte, b []byte) (text, rest []byte) {
	if enc == encUTF16 || enc == encUTF16BE {
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return b[:i], b[i+2:]
			}
		}
		return b, nil
	}
	for i, c := range b {
		if c == 0 {
			return b[:i], b[i+1:]
		}
	}
	return b, nil
}

func splitByte(b []byte, sep byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == sep {
			out = append(out, b[start:i])
			start = i + 1
		}
	}
	return append(out, b[start:])
}

// joinValues is a field's several values as one, as players show them, each once: a FLAC that
// names its album artist under ALBUMARTIST and ALBUM ARTIST shows it once, not "Björk, Björk".
func joinValues(v []string) string {
	var out []string
next:
	for _, s := range v {
		for _, o := range out {
			if strings.EqualFold(o, s) {
				continue next
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}
