// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"unicode"
)

// Printable returns text safe to hand a terminal or a desktop: each control character, C0 and
// C1 and DEL alike, other than those in keep, becomes a space, so text from a tag, a station or
// a server cannot send an escape sequence. Bidirectional controls, which reorder how a line
// reads, are dropped, and each byte that is not UTF-8 becomes U+FFFD.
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
