// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Add puts a server the user added among the sources, as [sourcelist.Follower.Add] does. The
// active source stays active.
//
// Parameters:
//   - src: the server. A key the lineup already holds changes nothing.
func (s *Lineup) Add(src *source.Connection) {
	activeKey := s.activeKey()

	s.follower.Add(src)

	s.index = max(s.indexOf(activeKey), 0)
}

// Take lists the sources as the registry lists them now, as [sourcelist.Follower.Take] does. The
// active source stays active while it is listed. Otherwise the first source becomes active and a
// new generation starts.
//
// Parameters:
//   - listing: what the registry lists.
//
// Returns:
//   - bool: whether the active source changed.
func (s *Lineup) Take(listing *source.Listing) bool {
	activeKey := s.activeKey()

	s.follower.Take(listing)

	index := s.indexOf(activeKey)
	if index >= 0 {
		s.index = index

		return false
	}

	s.index = 0

	if activeKey == "" && len(listing.Sources) == 0 {
		return false
	}

	s.Bump()

	return true
}

// Replace puts a server the user signed in to again or edited in place of its old connection,
// as [sourcelist.Follower.Replace] does. The active source stays active.
//
// Parameters:
//   - src: the server. A key the lineup does not hold changes nothing.
//
// Returns:
//   - bool: whether the server is the active source.
func (s *Lineup) Replace(src *source.Connection) bool {
	activeKey := s.activeKey()

	if !s.follower.Replace(src) {
		return false
	}

	s.index = max(s.indexOf(activeKey), 0)

	return src.Key == activeKey
}

// Drop removes the source with key, as when the user removes a server. When the source was
// active, the first source becomes active and a new generation starts, which cancels the requests
// made for the removed one.
//
// Parameters:
//   - key: the key of the source. A key the lineup does not hold changes nothing.
//
// Returns:
//   - bool: whether the active source changed.
func (s *Lineup) Drop(key string) bool {
	activeKey := s.activeKey()

	if !s.follower.Drop(key) {
		return false
	}

	if key == activeKey {
		s.index = 0
		s.Bump()

		return true
	}

	s.index = max(s.indexOf(activeKey), 0)

	return false
}
