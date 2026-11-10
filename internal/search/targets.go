// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Limits on the matches a search asks of each source.
const (
	// LimitAll is the most matches of each kind asked of each source when every source is
	// searched. The Search view shows fewer.
	LimitAll = 10
	// LimitOne is the most matches of each kind asked of the one source in scope.
	LimitOne = 50
)

// Limit returns the most matches of each kind a search asks of each source it asks.
//
// Parameters:
//   - scope: the Key or Name of the one source to ask, or "" for every source in search, as
//     [Targets] takes it.
//
// Returns:
//   - int: [LimitOne] for a search scoped to one source, and [LimitAll] otherwise.
func Limit(scope string) int {
	if scope != "" {
		return LimitOne
	}

	return LimitAll
}

// Compare orders sources as their answers show, which is the order the sidebar lists them in:
// Local first, then by name. [source.CompareNamed] decides it.
//
// Parameters:
//   - left: one source.
//   - right: the other source.
//
// Returns:
//   - int: a negative number when left comes first, a positive one when right does, and 0
//     otherwise.
func Compare(left, right Participant) int {
	return source.CompareNamed(left.Key, left.Name, right.Key, right.Name)
}
