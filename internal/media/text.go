// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// CleanText makes text a station or a station directory sends safe to show and store. A value
// that is not UTF-8 is read as Latin-1, which many stations send. Control characters, such as the
// escapes that would drive a terminal, and byte order marks become spaces. Runs of spaces join,
// and the text is cut to at most limit bytes, between runes.
//
// Parameters:
//   - value: the text, as the station or the directory sent it, such as a header value.
//   - limit: the most bytes kept.
//
// Returns:
//   - string: the text, or "" when nothing printable is left.
func CleanText(value string, limit int) string {
	if !utf8.ValidString(value) {
		latin1 := make([]rune, 0, len(value))
		for i := range len(value) {
			latin1 = append(latin1, rune(value[i]))
		}

		value = string(latin1)
	}

	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\uFEFF' {
			return ' '
		}

		return r
	}, value)

	value = strings.Join(strings.Fields(value), " ")

	// Whole runes come off the end, so the text stays valid UTF-8.
	for len(value) > limit {
		_, size := utf8.DecodeLastRuneInString(value)

		value = value[:len(value)-size]
	}

	return strings.TrimSpace(value)
}
