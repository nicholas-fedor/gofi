// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
)

// rowZone is a row of a column of the Artists view. A click selects it and a double-click acts
// on it as enter does. The wheel over it moves the cursor of its column.
type rowZone struct {
	// Pane is the row's column.
	Pane pane
	// Index is the row's place in the column's listing.
	Index int
}

// Click acts on a click of one of the Artists view's zones. A row moves the focus to its column
// and selects it. That lists what the row holds in the next column, as moving the cursor there
// does. A click on the source picker opens the source menu, which takes every click while it
// shows.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
//   - bool: whether the zone is the Artists view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Click(tag); ok {
		return cmd, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	return s.point(zone.Pane, zone.Index), true
}

// Context opens no context menu, since no zone of the view has one.
//
// Parameters:
//   - tag: unused.
//
// Returns:
//   - []menu.ContextItem: nil.
//   - tea.Cmd: nil.
//   - bool: always false.
func (s *State) Context(any) ([]menu.ContextItem, tea.Cmd, bool) {
	return nil, nil, false
}

// DoubleClick acts on a double-click of a row as enter does: it moves into an artist's albums,
// and plays an album or an album from a track.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the commands of the pick and the play command, or nil.
//   - bool: whether the zone is one the Artists view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	picked := s.point(zone.Pane, zone.Index)

	return tea.Batch(picked, s.act(keymap.Enter)), true
}

// Scroll acts on a step of the wheel over a row: it moves the focus to the row's column and its
// cursor, as the arrow keys do. While the source menu shows, the wheel moves its cursor instead.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
//   - bool: whether the zone is one the Artists view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	s.focus = zone.Pane

	return s.move(key), true
}

// point moves the focus to a column and puts its cursor on a row that a click picked. Then it
// asks for the pages the column may now show and picks the row, as move does.
//
// Parameters:
//   - pane: the column.
//   - index: the row.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (s *State) point(pane pane, index int) tea.Cmd {
	s.focus = pane

	switch pane {
	case paneArtists:
		s.artists.Point(index)

		return tea.Batch(s.loadArtists(), s.pickArtist())
	case paneAlbums:
		s.albums.Point(index)

		return tea.Batch(s.loadAlbums(), s.pickAlbum())
	case paneTracks:
		s.trackList.Point(index, s.rows, len(s.tracks))

		return nil
	default:
		return nil
	}
}

// markColumn marks the rows of a column of the Artists view. Notes, such as a loading line, get
// no zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - pane: the column.
//   - col: the column as drawn.
func markColumn(cv *canvas.Canvas, pane pane, col *column.Column) {
	area := &col.Area

	for i := range min(len(col.Lines), area.Height-table.HeaderRows) {
		if col.Lines[i].Gap == column.GapNone {
			cv.Mark(area.Col, area.Row+table.HeaderRows+i, area.Width, 1, rowZone{Pane: pane, Index: col.First + i})
		}
	}
}
