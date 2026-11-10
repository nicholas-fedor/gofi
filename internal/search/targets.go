// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"cmp"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Participant is a source a search can ask.
type Participant struct {
	// Searcher answers the source's searches.
	Searcher source.Searcher
	// Key is the key the source is registered under in a [source.Registry], such as "local" or
	// "subsonic:3".
	Key string
	// Name is what the user calls the source, such as "attic".
	Name string
	// InSearch reports whether a search of every source asks this one. A search scoped to the
	// source asks it either way.
	InSearch bool
}

// Limits on the matches a search asks of each source.
const (
	// LimitAll is the most matches of each kind asked of each source when every source is
	// searched. The Search view shows fewer.
	LimitAll = 10
	// LimitOne is the most matches of each kind asked of the one source in scope.
	LimitOne = 50
)

// Targets returns the participants a search asks, in a new slice. An empty scope selects every
// participant that is in search, in the order of all. Any other scope selects the one
// participant whose Key or Name it is, whether that participant is in search or not. A Key
// match comes before a Name match.
//
// Parameters:
//   - all: every participant, in display order.
//   - scope: the Key or Name of the one participant to ask, or "" for every one in search.
//
// Returns:
//   - []Participant: the participants to ask, empty when scope matches none.
func Targets(all []Participant, scope string) []Participant {
	if scope == "" {
		return slices.DeleteFunc(slices.Clone(all), func(p Participant) bool { return !p.InSearch })
	}

	i := slices.IndexFunc(all, func(p Participant) bool { return p.Key == scope })
	if i < 0 {
		i = slices.IndexFunc(all, func(p Participant) bool { return p.Name == scope })
	}

	if i < 0 {
		return nil
	}

	return []Participant{all[i]}
}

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
