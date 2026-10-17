// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// add puts a server the user added into the set, after the local files and among the other
// servers by name, as [connectSources] orders them at startup. The active source stays active.
//
// Parameters:
//   - src: the server. A key the set already holds changes nothing.
func (s *sourceSet) add(src Source) {
	if slices.ContainsFunc(s.list, func(each Source) bool { return each.Key == src.Key }) {
		return
	}

	index := s.place(&src)

	s.list = slices.Insert(s.list, index, src)

	if index <= s.index && len(s.list) > 1 {
		s.index++
	}
}

// replace puts a server the user signed in to again or edited in place of its old connection.
// It keeps its place, or moves among the other servers by name when its name changed, and the
// active source stays active. Its counts and status start over.
//
// Parameters:
//   - src: the server. A key the set does not hold changes nothing.
//
// Returns:
//   - bool: whether the server is the active source.
func (s *sourceSet) replace(src Source) bool {
	index := slices.IndexFunc(s.list, func(each Source) bool { return each.Key == src.Key })
	if index < 0 {
		return false
	}

	active, renamed := index == s.index, s.list[index].Name != src.Name
	activeKey := s.list[s.index].Key

	s.list[index] = src
	s.forget(src.Key)

	if renamed {
		s.list = slices.Delete(s.list, index, index+1)
		s.list = slices.Insert(s.list, s.place(&src), src)
		s.index = max(slices.IndexFunc(s.list, func(each Source) bool { return each.Key == activeKey }), 0)
	}

	return active
}

// place returns where a server goes in the set: after the local files, before the first server
// it sorts ahead of by name, as [connectSources] orders them at startup.
//
// Parameters:
//   - src: the server, which the set does not hold.
//
// Returns:
//   - int: the position.
func (s *sourceSet) place(src *Source) int {
	for i := range s.list {
		if s.list[i].Key != sources.LocalKey && compareServers(*src, s.list[i]) < 0 {
			return i
		}
	}

	return len(s.list)
}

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
	s.forget(key)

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
