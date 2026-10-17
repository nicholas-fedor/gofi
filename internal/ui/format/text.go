// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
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
