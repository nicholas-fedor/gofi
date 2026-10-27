// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Participant is a source a search can ask.
type Participant struct {
	// Searcher answers the source's searches.
	Searcher source.Searcher
	// Key is the key the source is registered under in a [source.Registry], such as "local" or
	// "navidrome:3".
	Key string
	// Name is what the user calls the source, such as "attic".
	Name string
	// InSearch reports whether a search of every source asks this one. A search scoped to the
	// source asks it either way.
	InSearch bool
}

// Targets returns the participants a search asks, in a new slice. An empty scope selects every
// participant that is in search, in the order of all. Any other scope selects the one
// participant whose Key or Name it is, whether that participant is in search or not, and a Key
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
