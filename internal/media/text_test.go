// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

// TestCleanText covers text losing control characters, such as a terminal escape, and byte
// order marks, joining its runs of spaces, reading a value that is not UTF-8 as Latin-1, and
// being cut between runes to the limit.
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
