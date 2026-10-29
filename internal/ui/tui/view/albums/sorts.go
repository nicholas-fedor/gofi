// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// ListFavorites lists the active source's favorite albums alone, from the top in a new
// generation, as a new order does.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (s *State) ListFavorites() tea.Cmd {
	if s.listsFavorites() {
		return nil
	}

	s.order.favorites = true

	return s.listAgain()
}

// SortBy chooses the order of the listing the view shows: every album of the active source, or
// the artist's albums while the artist filter is set. The choice stays for the session, and every
// album of the source lists again in place of its favorites alone. When the order in use changes,
// the active source is listed again from the top in a new generation, as a source switch does.
// The new generation cancels the requests made in the order before it. The artist filter stays.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same.
func (s *State) SortBy(chosen media.AlbumSort) tea.Cmd {
	before, favored := s.order.inUse(s.artist), s.listsFavorites()

	if s.artist.Ref != "" {
		s.order.artist = chosen
	} else {
		s.order.all, s.order.favorites = chosen, false
	}

	if s.order.inUse(s.artist) == before && !favored {
		return nil
	}

	return s.listAgain()
}

// listAgain lists the active source again from the top in a new generation.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) listAgain() tea.Cmd {
	s.deps.Lineup.Bump()
	s.Show()

	return s.Load()
}
