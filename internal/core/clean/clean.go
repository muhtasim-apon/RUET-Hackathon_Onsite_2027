// Package clean repairs text from outside that PostgreSQL cannot store: the zero
// character, half of an emoji (one surrogate without its partner) and broken UTF-8.
package clean

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	replacement = "\uFFFD" // the usual sign for an unreadable character
	escaped     = `\ufffd` // the same, as JSON writes it
)

// Text repairs plain text.
func Text(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, replacement), "\x00", replacement)
}

// JSON repairs the strings inside a JSON document, and leaves all else as it was.
func JSON(raw []byte) []byte {
	raw = bytes.ToValidUTF8(raw, []byte(replacement))
	if !bytes.Contains(raw, []byte(`\u`)) {
		return raw
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		if raw[i] != '\\' || i+1 == len(raw) {
			out = append(out, raw[i])
			i++
			continue
		}
		unit, ok := unitAt(raw, i)
		if !ok { // another escape, such as \n or \\
			out = append(out, raw[i], raw[i+1])
			i += 2
			continue
		}
		size := 6
		if utf16.IsSurrogate(unit) {
			if next, ok := unitAt(raw, i+size); ok && utf16.DecodeRune(unit, next) != '\uFFFD' {
				size = 12 // both halves of an emoji
			} else {
				unit = 0
			}
		}
		if unit == 0 {
			out = append(out, escaped...)
		} else {
			out = append(out, raw[i:i+size]...)
		}
		i += size
	}
	return out
}

// unitAt reads an escape such as \u0041 that starts at i.
func unitAt(raw []byte, i int) (rune, bool) {
	if i+6 > len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
	return rune(n), err == nil
}
