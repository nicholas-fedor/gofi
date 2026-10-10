// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/search"
)

// drop removes the source with key from the set, as when the user removes a server. When the
// source was active, the first source becomes active and a new generation starts, which
// cancels the requests made for the removed one.
//
// Parameters:
//   - key: the key of the source. A key the set does not hold changes nothing.
//
// Returns:
//   - bool: whether the active source changed.
func (s *sourceSet) drop(key string) bool {
	index := slices.IndexFunc(s.list, func(src Source) bool { return src.Key == key })
	if index < 0 {
		return false
	}

	s.list = slices.Delete(s.list, index, index+1)
	delete(s.totals, key)

	switch {
	case index == s.index:
		s.index = 0
		s.bump()

		return true
	case index < s.index:
		s.index--
	default:
		// A source after the active one leaves the active one where it is.
	}

	return false
}

// markInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source. A key the set does not hold changes nothing.
//   - on: whether the source is in search.
func (s *sourceSet) markInSearch(key string, on bool) {
	index := slices.IndexFunc(s.list, func(src Source) bool { return src.Key == key })
	if index >= 0 {
		s.list[index].InSearch = on
	}
}

// setMembers replaces the sources a search can ask, such as after a source joined or left
// search or was removed. The next query asks the new members. The results of the current one
// stay as they are.
//
// Parameters:
//   - all: the sources, in any order.
func (s *searchState) setMembers(all []search.Participant) {
	members := slices.Clone(all)
	slices.SortStableFunc(members, compareParticipants)

	s.members = members
}
