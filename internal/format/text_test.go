// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

// TestCapitalized covers a first letter put in capitals, including one past ASCII, and empty text,
// which is left empty.
func TestCapitalized(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{"navidrome": "Navidrome", "élan vital": "Élan vital", "": "", "Up": "Up"} {
		assert.Equal(t, want, Capitalized(text), "%q", text)
	}
}

// TestCleanText covers text losing byte order marks and control characters such as a terminal
// escape, and its runs of spaces joining. A value that is not UTF-8 is read as Latin-1. The text is
// cut between runes to the limit.
func TestCleanText(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"  Groove   Salad ":            "Groove Salad",
		"Ambient\x1b[2J\x1b]0;x\x07":   "Ambient [2J ]0;x",
		"Caf\xe9 del Mar":              "Café del Mar",
		"Latin-1 C1\x9b31m":            "Latin-1 C1 31m",
		"line\r\nbreak\ttab":           "line break tab",
		"C1\u009b31m":                  "C1 31m",
		"\uFEFFzero width":             "zero width",
		"\x00\x01":                     "",
		"Björk & Sinéad O'Connor live": "Björk & Sinéad O'Connor live",
	}

	for value, want := range tests {
		assert.Equal(t, want, CleanText(value, 200), value)
	}

	long := CleanText(strings.Repeat("é", 200), 200)
	assert.True(t, utf8.ValidString(long), "the cut keeps whole runes")
	assert.Equal(t, strings.Repeat("é", 100), long)
	assert.Equal(t, "éé", CleanText(strings.Repeat("é", 10), 5))
}

// TestPrintable covers text from a tag made safe to show:
//   - an OSC 52 clipboard write, a C1 control, DEL, and a bidirectional override lose their power.
//   - a byte that is not UTF-8 becomes U+FFFD.
//   - the control characters the caller keeps stay.
func TestPrintable(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		text, keep, want string
	}{
		"plain":         {text: "Dissolved Girl", keep: "", want: "Dissolved Girl"},
		"clipboard":     {text: "Angel\a\x1b]52;c;Y2F0\a", keep: "", want: "Angel  ]52;c;Y2F0 "},
		"c1 and delete": {text: "a\u009bb\x7fc", keep: "", want: "a b c"},
		"bidi override": {text: "exe.\u202egpj", keep: "", want: "exe.gpj"},
		"not utf-8":     {text: "caf\xe9", keep: "", want: "caf\ufffd"},
		"kept newline":  {text: "one\ntwo\tthree", keep: "\n", want: "one\ntwo three"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, Printable(tc.text, tc.keep))
		})
	}
}
