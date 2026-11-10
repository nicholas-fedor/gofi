// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"cmp"
	"strings"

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

// Compare orders sources as the design does: Local first, then by name.
//
// Parameters:
//   - left: one source.
//   - right: the other source.
//
// Returns:
//   - int: a negative number when left comes first, a positive one when right does, and 0
//     otherwise.
func Compare(left, right Participant) int {
	return cmp.Or(
		cmp.Compare(localRank(left), localRank(right)),
		strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)),
		strings.Compare(left.Key, right.Key),
	)
}

// localRank ranks Local before every other source.
//
// Parameters:
//   - member: the source.
//
// Returns:
//   - int: 0 for Local and 1 for any other source.
func localRank(member Participant) int {
	if member.Key == source.LocalKey {
		return 0
	}

	return 1
}
