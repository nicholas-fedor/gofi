// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// sorts is the sort side of the Albums view's pickers. Its menu offers the orders the active
// source offers and, below a rule, Favorites only, while the view offers it. It offers nothing
// while the album detail shows.
type sorts struct {
	// state is the view.
	state *State
}

// The Albums view's orders serve its pickers.
var _ view.Sorts = sorts{state: nil}

// InUse returns the entry the view lists in: Favorites only, or the order in use.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	state := o.state
	if state.FavoritesOnly() {
		return len(state.order.offered)
	}

	return max(slices.Index(state.order.offered, state.Order()), 0)
}

// Names returns the sort menu's entries: each order the active source offers, and Favorites only
// last while the view offers it.
//
// Returns:
//   - []string: the entries, or nil while the album detail shows.
func (o sorts) Names() []string {
	state := o.state
	if state.detail.Showing() {
		return nil
	}

	names := make([]string, 0, len(state.order.offered)+1)
	for _, order := range state.order.offered {
		names = append(names, caption.SortName(order))
	}

	if state.FavoritesOffered() {
		names = append(names, caption.FavoritesOnly)
	}

	return names
}

// Rule returns the entry a rule shows above: Favorites only, while the view offers it.
//
// Returns:
//   - int: the entry, or 0 for no rule.
func (o sorts) Rule() int {
	if !o.state.FavoritesOffered() {
		return 0
	}

	return len(o.state.order.offered)
}

// Sort lists the albums in the order chosen, or the favorite albums alone for Favorites only.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists in it already.
func (o sorts) Sort(at int) tea.Cmd {
	state := o.state

	switch {
	case at < len(state.order.offered):
		return state.SortBy(state.order.offered[at])
	case state.FavoritesOffered():
		return state.ListFavorites()
	default:
		return nil
	}
}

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
	s.rt.Lineup.Bump()
	s.Show()

	return s.Load()
}
