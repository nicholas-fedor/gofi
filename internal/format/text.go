// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Capitalized returns text with its first letter in capitals, such as an error's text that
// starts a status line.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text.
func Capitalized(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}

	return string(unicode.ToUpper(first)) + text[size:]
}

// CleanText makes text a station or a station directory sends safe to show and store. A value
// that is not UTF-8 is read as Latin-1, which many stations send. Control characters and byte
// order marks become spaces. The control characters include the escape character, which starts a
// terminal's escape sequences. Runs of spaces join. The text is cut between runes to at most limit
// bytes.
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

	// The cut removes whole runes from the end. The text is then valid UTF-8.
	for len(value) > limit {
		_, size := utf8.DecodeLastRuneInString(value)

		value = value[:len(value)-size]
	}

	return strings.TrimSpace(value)
}

// Printable returns text safe to hand a terminal or a desktop. Each control character other than
// those in keep becomes a space, C0 and C1 and DEL alike. This way text from a tag, a station or
// a server cannot send an escape sequence. Bidirectional controls, which reorder how a line
// reads, are dropped. Each byte that is not UTF-8 becomes U+FFFD.
//
// Parameters:
//   - text: the text.
//   - keep: the control characters to leave as they are, such as a newline.
//
// Returns:
//   - string: the text, safe to show.
func Printable(text, keep string) string {
	return strings.Map(func(char rune) rune {
		switch {
		case unicode.Is(unicode.Bidi_Control, char):
			return -1
		case unicode.IsControl(char) && !strings.ContainsRune(keep, char):
			return ' '
		default:
			return char
		}
	}, text)
}
