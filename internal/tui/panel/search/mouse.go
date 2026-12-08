// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// scopeZone is the scope at the right of the open search box, which a click moves on.
type scopeZone struct{}

// Click acts on a click of one of the Search view's zones. A row moves the focus to the results
// and selects its result. A group's header searches its source alone, as its see all does, or
// every source again while one source is searched. The scope searches the next scope, as ] does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command that starts the search in a new scope, or nil.
//   - bool: whether the zone is the Search view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case results.RowZone:
		s.list.Select(zone.Row)

		s.typing = false

		return nil, true
	case results.GroupZone:
		if s.list.Scope() != "" {
			return s.setScope(""), true
		}

		return s.setScope(zone.Key), true
	case scopeZone:
		return s.cycleScope(1), true
	default:
		return nil, false
	}
}

// Context acts on a right click of a track the search found: it selects the track, as a click
// does, and gives the entries of its context menu that are the view's own: Play and Add to queue.
// The other results give none.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the track's title and the detail's own entries of its menu.
//   - tea.Cmd: nil, as selecting a result loads nothing.
//   - bool: whether the zone is a track's row.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	zone, ok := tag.(results.RowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	s.list.Select(zone.Row)

	s.typing = false

	track, ok := s.list.FocusedTrack()
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	return view.ContextMenu{Title: track.Title, Entries: view.PlayEntries(), Places: nil}, nil, true
}

// CursorZone returns the tag of the row of the result under the cursor, whose menu the menu key
// opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	row, ok := s.list.Selected()
	if !ok {
		return nil
	}

	return results.RowZone{Row: row}
}

// DoubleClick acts on a double-click of a row: it selects the result and plays or opens it, as
// enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command enter starts on the result, or nil.
//   - bool: whether the zone is one the Search view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if _, ok := tag.(results.RowZone); !ok {
		return nil, false
	}

	s.Click(tag)

	return s.enter(), true
}

// Scroll acts on a step of the wheel over a row. It moves the focus to the results and scrolls
// them 3 lines, and the cursor remains on its result.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since scrolling starts nothing.
//   - bool: whether the zone is one the Search view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(results.RowZone); !ok {
		return nil, false
	}

	s.typing = false
	s.list.Wheel(key)

	return nil, true
}

// ScrollTo shows the window that a press or a drag on the results' scrollbar selects. The cursor
// stays on its result.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: nil, since scrolling starts nothing.
//   - bool: whether the scrollbar is the results'.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	return nil, s.list.ScrollTo(to)
}
