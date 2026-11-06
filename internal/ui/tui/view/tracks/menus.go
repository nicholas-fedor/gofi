// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// sortLabel names the order of the Tracks view's listing. The local files list by each track's
// artist, then album and track number, and the servers list their tracks the way they keep them.
const sortLabel = "Artist"

// activate returns the command that asks the TUI to make another source the active one.
//
// Parameters:
//   - key: the source, or "" to step through the sources by step.
//   - step: how many places to step, when key is "".
//
// Returns:
//   - tea.Cmd: the command, whose message is a [view.ActivateSourceMsg].
func activate(key string, step int) tea.Cmd {
	return func() tea.Msg { return view.ActivateSourceMsg{Key: key, Step: step} }
}

// choose acts on an entry chosen in a menu: a source asks the TUI to make it the active one, and
// an order lists every track, or the favorite tracks alone after the first entry.
//
// Parameters:
//   - open: the menu the entry was chosen in.
//   - at: the entry.
//
// Returns:
//   - tea.Cmd: the command the choice starts, or nil.
func (s *State) choose(open menu.Which, at int) tea.Cmd {
	if open == menu.Sources {
		choices := s.rt.Lineup.Choices()
		if at >= len(choices) {
			return nil
		}

		return activate(choices[at].Key, 0)
	}

	if at > 0 && s.rt.Favorites != nil {
		return s.listFavorites()
	}

	return s.listEvery()
}

// entries returns how many entries a menu lists.
//
// Parameters:
//   - open: the menu.
//
// Returns:
//   - int: the entries.
func (s *State) entries(open menu.Which) int {
	if open == menu.Sources {
		return len(s.rt.Lineup.Choices())
	}

	return len(s.sortNames())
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
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (s *State) listFavorites() tea.Cmd {
	if s.favorites {
		return nil
	}

	s.favorites = true
	s.list.Reset(s.list.Key(), 0, nil)

	return s.Open()
}

// menuKey acts on a key press while a menu shows. The sort menu's key opens the sort menu from
// the source menu while gofi keeps favorites, and the source menu's key opens the source menu
// from the sort menu. The open menu takes the other keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command an entry chosen starts, or nil.
//   - bool: whether the menu took the key, which it does for every key but the quit keys.
func (s *State) menuKey(key string) (tea.Cmd, bool) {
	open := s.bar.Showing()

	switch {
	case key == keymap.SortMenu && open == menu.Sources:
		s.openSorts()

		return nil, true
	case key == keymap.SourceMenu && open == menu.Sorts:
		s.openSources()

		return nil, true
	default:
		// The open menu acts on the key.
	}

	at, ok := s.bar.Key(key, s.entries(open))
	if at < 0 {
		return nil, ok
	}

	return s.choose(open, at), true
}

// menuRows returns the entries of the open menu as the menu draws them: each source with its
// status and album count, or the orders.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []menu.Row: the rows, or nil while no menu shows.
func (s *State) menuRows(pal *style.Palette) []menu.Row {
	switch s.bar.Showing() {
	case menu.Sources:
		choices := s.rt.Lineup.Choices()
		rows := make([]menu.Row, 0, len(choices))

		for i := range choices {
			choice := &choices[i]

			rows = append(rows, sourcecard.MenuRow(choice.Name, choice.Status, choice.Count, choice.Counted, pal))
		}

		return rows
	case menu.Sorts:
		return menu.SortRows(s.sortNames(), pal)
	default:
		return nil
	}
}

// openSorts opens the sort menu with the cursor on the order the view lists in, while gofi keeps
// favorites. The sort menu then offers Favorites only beside the one order. Without favorites
// there is nothing to choose, and the menu stays closed.
func (s *State) openSorts() {
	if s.rt.Favorites == nil {
		return
	}

	at := 0
	if s.favorites {
		at = 1
	}

	s.bar.Open(menu.Sorts, at)
}

// openSources opens the source menu with the cursor on the active source.
func (s *State) openSources() {
	src, _ := s.rt.Lineup.Active()
	at := slices.IndexFunc(s.rt.Lineup.Choices(), func(choice view.Choice) bool { return choice.Key == src.Key })

	s.bar.Open(menu.Sources, at)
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

// pickerKey acts on the keys of the panel's pickers: [ and ] ask the TUI to make the source
// before or after the active one active, ctrl+s opens the source menu, and ctrl+o the sort menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask for another source, or nil.
//   - bool: whether the key is a picker's.
func (s *State) pickerKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.PrevSource:
		return activate("", -1), true
	case keymap.NextSource:
		return activate("", 1), true
	case keymap.SourceMenu:
		s.openSources()

		return nil, true
	case keymap.SortMenu:
		s.openSorts()

		return nil, true
	default:
		return nil, false
	}
}

// sortNames returns the sort menu's entries: the one order the view lists in, and Favorites only
// below a rule while gofi keeps favorites.
//
// Returns:
//   - []string: the entries, in order.
func (s *State) sortNames() []string {
	if s.rt.Favorites == nil {
		return []string{sortLabel}
	}

	return []string{sortLabel, caption.FavoritesOnly}
}
