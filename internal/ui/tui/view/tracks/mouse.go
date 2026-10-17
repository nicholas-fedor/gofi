// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// RowZone is a row of the Tracks view. A click selects the track, a double-click plays it, and
// the wheel moves the cursor.
type RowZone struct {
	// Index is the track's place in the listing.
	Index int
}

// Click acts on a click of a row: it selects the track.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the zone is the Tracks view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	return s.point(zone.Index), true
}

// DoubleClick acts on a double-click of a row: it plays the track, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show and the play command, or nil.
//   - bool: whether the zone is one the Tracks view opens.
func (s *State) DoubleClick(tag any, src *Source) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	load := s.point(zone.Index)
	play, _ := s.Key(keymap.Enter, src)

	return tea.Batch(load, play), true
}

// Scroll acts on a step of the wheel over a row: it moves the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
//   - bool: whether the zone is one the Tracks view scrolls.
func (s *State) Scroll(tag any, key string, src *Source) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key, src)

	return cmd, true
}

// point puts the cursor on a track a click picked, keeping the rows that show where they are,
// and asks for the tracks the list may now show.
//
// Parameters:
//   - index: the track's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
func (s *State) point(index int) tea.Cmd {
	s.pos.Point(index, s.rows, s.tracks.Bound())
	s.follow()

	return s.load()
}
