// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// add puts a server the user added into the lineup, after the local files and among the other
// servers by name, as [source.Compare] orders them. The active source stays active.
//
// Parameters:
//   - src: the server. A key the lineup already holds changes nothing.
func (s *lineup) add(src *source.Connection) {
	if slices.ContainsFunc(s.list, func(each source.Connection) bool { return each.Key == src.Key }) {
		return
	}

	index := s.place(src)

	s.list = slices.Insert(s.list, index, *src)

	if index <= s.index && len(s.list) > 1 {
		s.index++
	}
}

// take lists the sources as the registry lists them now, so a source added, edited, renamed or
// removed anywhere, such as through gofi source on the running gofi, shows at once. A source
// keeps the status its calls told while the registry has not built it again, and the music
// folders keep their place in search. A source built again, or removed, forgets its counts. The
// active source stays active while it is listed. Otherwise the first source becomes active and a
// new generation starts.
//
// Parameters:
//   - listing: what the registry lists.
//
// Returns:
//   - bool: whether the active source changed.
func (s *lineup) take(listing *source.Listing) bool {
	activeKey := ""
	if src, ok := s.active(); ok {
		activeKey = src.Key
	}

	list := slices.Clone(listing.Sources)

	for i := range list {
		s.keep(&list[i], listing.Builds[list[i].Key])
	}

	for i := range s.list {
		if _, listed := listing.Builds[s.list[i].Key]; !listed {
			s.forget(s.list[i].Key)
		}
	}

	s.list, s.builds = list, maps.Clone(listing.Builds)

	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == activeKey })
	if index >= 0 {
		s.index = index

		return false
	}

	s.index = 0

	if activeKey == "" && len(s.list) == 0 {
		return false
	}

	s.bump()

	return true
}

// keep carries what the lineup knows of a source over to its new listing: the status its calls
// told while the registry has not built it again, and the music folders' place in search. A
// source the registry built again since the lineup's last listing forgets its counts.
//
// Parameters:
//   - src: the source as the registry lists it now, which keep changes in place.
//   - build: how many times the registry put it.
func (s *lineup) keep(src *source.Connection, build uint64) {
	held, ok := s.byKey(src.Key)
	if !ok {
		return
	}

	if src.Key == source.LocalKey {
		src.InSearch = held.InSearch
	}

	known, seen := s.builds[src.Key]

	switch {
	case !seen || known == build:
		src.Status = held.Status
	default:
		s.forget(src.Key)
	}
}

// replace puts a server the user signed in to again or edited in place of its old connection.
// It keeps its place, or moves among the other servers by name when its name changed, and the
// active source stays active. Its counts and status start over.
//
// Parameters:
//   - src: the server. A key the lineup does not hold changes nothing.
//
// Returns:
//   - bool: whether the server is the active source.
func (s *lineup) replace(src *source.Connection) bool {
	index := slices.IndexFunc(s.list, func(each source.Connection) bool { return each.Key == src.Key })
	if index < 0 {
		return false
	}

	active, renamed := index == s.index, s.list[index].Name != src.Name
	activeKey := s.list[s.index].Key

	s.list[index] = *src
	s.forget(src.Key)

	if renamed {
		s.list = slices.Delete(s.list, index, index+1)
		s.list = slices.Insert(s.list, s.place(src), *src)
		s.index = max(slices.IndexFunc(s.list, func(each source.Connection) bool { return each.Key == activeKey }), 0)
	}

	return active
}

// place returns where a server goes in the lineup: before the first source it sorts ahead of, as
// [source.Compare] orders them, so after the local files and among the other servers by name.
//
// Parameters:
//   - src: the server, which the lineup does not hold.
//
// Returns:
//   - int: the position.
func (s *lineup) place(src *source.Connection) int {
	for i := range s.list {
		if source.Compare(*src, s.list[i]) < 0 {
			return i
		}
	}

	return len(s.list)
}

// drop removes the source with key from the lineup, as when the user removes a server. When the
// source was active, the first source becomes active and a new generation starts, which
// cancels the requests made for the removed one.
//
// Parameters:
//   - key: the key of the source. A key the lineup does not hold changes nothing.
//
// Returns:
//   - bool: whether the active source changed.
func (s *lineup) drop(key string) bool {
	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == key })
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
//   - key: the key of the source. A key the lineup does not hold changes nothing.
//   - on: whether the source is in search.
func (s *lineup) markInSearch(key string, on bool) {
	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == key })
	if index >= 0 {
		s.list[index].InSearch = on
	}
}
