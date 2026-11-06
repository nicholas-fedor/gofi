// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// sorts is the sort side of the Tracks view's pickers. Its menu offers the one order the view
// lists in and, below a rule, Favorites only, while gofi keeps favorites.
type sorts struct {
	// state is the view.
	state *State
}

// sortLabel names the order of the Tracks view's listing. The local files list by each track's
// artist, then album and track number, and the servers list their tracks the way they keep them.
const sortLabel = "Artist"

// The Tracks view's orders serve its pickers.
var _ view.Sorts = sorts{state: nil}

// InUse returns the entry the view lists in: Favorites only, or the one order.
//
// Returns:
//   - int: 1 while Favorites only lists, or 0.
func (o sorts) InUse() int {
	if o.state.favorites {
		return 1
	}

	return 0
}

// Names returns the sort menu's entries: the one order and Favorites only.
//
// Returns:
//   - []string: the entries, or nil while gofi keeps no favorites, which leaves the menu nothing
//     to offer.
func (o sorts) Names() []string {
	if o.state.rt.Favorites == nil {
		return nil
	}

	return []string{sortLabel, caption.FavoritesOnly}
}

// Rule returns the entry a rule shows above: Favorites only.
//
// Returns:
//   - int: 1.
func (sorts) Rule() int {
	return 1
}

// Sort lists every track, or the favorite tracks alone after the first entry.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (o sorts) Sort(at int) tea.Cmd {
	if at > 0 {
		return o.state.listFavorites()
	}

	return o.state.listEvery()
}

// listEvery lists every track of the source again, from the top, in place of its favorites.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists every track already.
func (s *State) listEvery() tea.Cmd {
	if !s.favorites {
		return nil
	}

	// A listing of no generation is listed again at once, from the source's first track.
	s.favorites = false
	s.list.Reset(s.list.Key(), 0, nil)

	return s.Open()
}

// listFavorites lists the source's favorite tracks alone, from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already or gofi
//     keeps no favorites.
func (s *State) listFavorites() tea.Cmd {
	if s.favorites || s.rt.Favorites == nil {
		return nil
	}

	s.favorites = true
	s.list.Reset(s.list.Key(), 0, nil)

	return s.Open()
}

// order returns the sort picker's text: the order the view lists in, or Favorites only.
//
// Returns:
//   - string: the text.
func (s *State) order() string {
	if s.favorites {
		return caption.FavoritesOnly
	}

	return sortLabel
}
