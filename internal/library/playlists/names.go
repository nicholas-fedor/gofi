// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean returns a name as a playlist keeps it, with its words joined by single spaces. The CLI
// joins the words of a name the same way.
//
// Parameters:
//   - name: the name as given.
//
// Returns:
//   - string: the name without leading, trailing or repeated white space.
func Clean(name string) string {
	return cleanName(name)
}

// checkName refuses a name no playlist may take.
//
// Parameters:
//   - name: the cleaned name.
//
// Returns:
//   - error: [ErrBadName] for an empty or overlong name, or one with control characters, or nil.
func checkName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > maxName || !utf8.ValidString(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}

	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}

	return nil
}

// cleanName joins the words of a name by single spaces.
//
// Parameters:
//   - name: the name as given.
//
// Returns:
//   - string: the cleaned name.
func cleanName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// foldKey returns the form of a name that two names differing only in case share, as
// [strings.EqualFold] compares them. Each letter becomes the least rune of its case-folding orbit.
// So Ä and ä share a key, and so do K and the Kelvin sign.
//
// Parameters:
//   - name: the cleaned name.
//
// Returns:
//   - string: the key.
func foldKey(name string) string {
	runes := []rune(name)
	for i, r := range runes {
		runes[i] = leastFold(r)
	}

	return string(runes)
}

// leastFold returns the least rune of a rune's case-folding orbit.
//
// Parameters:
//   - r: the rune.
//
// Returns:
//   - rune: the least rune that [unicode.SimpleFold] reaches from r, which may be r.
func leastFold(r rune) rune {
	least := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		least = min(least, next)
	}

	return least
}
