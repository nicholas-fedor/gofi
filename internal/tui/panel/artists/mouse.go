// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// nameZone is the Artists column's title while the source lists its artists by name. A click
// lists them by name, or runs that order the other way while it is in use.
type nameZone struct{}

// rowZone is a row of a column of the Artists view. A click selects it and a double-click acts
// on it as enter does. The wheel over it scrolls its column.
type rowZone struct {
	// Pane is the row's column.
	Pane pane
	// Index is the row's place in the column's listing.
	Index int
}

// columnBar names the scrollbar of a column of the Artists view in its [scrollbar.Zone].
type columnBar struct {
	// Pane is the column the bar scrolls.
	Pane pane
}

// Click acts on a click of one of the Artists view's zones. A row moves the focus to its column
// and selects it. The next column then lists the row's albums or tracks, as it does when the
// cursor moves there. A click on a picker opens its menu, which takes every click while it shows.
// A click on the Artists column's title lists the artists by name, or runs that order the other
// way.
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

	switch zone := tag.(type) {
	case rowZone:
		return s.point(zone.Pane, zone.Index), true
	case nameZone:
		return s.sortBy(catalog.ArtistName), true
	default:
		return nil, false
	}
}

// Hover puts the cursor of the open source or sort menu on the entry the pointer is over.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *State) Hover(tag any) {
	s.pickers.Hover(tag)
}

// Context acts on a right click of a row: it selects the row, as a click does, and gives the
// entries of its context menu, each doing what its key does in the row's column:
//   - an artist: Open and Add to queue.
//   - an album: Play and Add to queue.
//   - a track: Play, Add to queue and Add album.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the row's title and the view's own entries of its menu.
//   - tea.Cmd: what selecting the row started, or nil.
//   - bool: whether the zone has a menu.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	cmd := s.point(zone.Pane, zone.Index)
	row, _ := s.Focused()
	own := view.ContextMenu{Title: row.Title(), Entries: view.TrackEntries(), Places: nil}

	switch zone.Pane {
	case paneArtists:
		own.Entries = []menu.ContextItem{
			{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter},
			{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
		}
	case paneAlbums:
		own.Entries = view.PlayEntries()
	default:
		// A track takes the track entries.
	}

	return own, cmd, true
}

// CursorZone returns the tag of the row under the cursor of the column with focus, whose menu the
// menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if _, ok := s.Focused(); !ok {
		return nil
	}

	return rowZone{Pane: s.focus, Index: s.visible(s.focus, s.rows).Cursor}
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

// Scroll acts on a step of the wheel over a row: it scrolls the row's column 3 rows and leaves
// the column's cursor and the focus where they are. While the source menu shows, the wheel moves
// its cursor instead.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
//   - bool: whether the zone is one the Artists view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if cmd, ok := s.pickers.Scroll(tag, key); ok {
		return cmd, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	switch zone.Pane {
	case paneArtists:
		s.artists.Wheel(key)

		return s.loadArtists(), true
	case paneAlbums:
		s.albums.Wheel(key)

		return s.loadAlbums(), true
	case paneTracks:
		s.trackList.Wheel(key, s.rows, len(s.tracks))

		return nil, true
	default:
		return nil, true
	}
}

// ScrollTo shows the window a press or a drag on a column's scrollbar scrolls to. The column's
// cursor and the focus stay where they are.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil while a drag moves the thumb.
//   - bool: whether the scrollbar is one of the Artists view's.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	bar, ok := to.ID.(columnBar)
	if !ok {
		return nil, false
	}

	switch bar.Pane {
	case paneArtists:
		s.artists.ScrollTo(to.First, to.Visible)

		return s.artists.LoadFor(to, s.loadArtists), true
	case paneAlbums:
		s.albums.ScrollTo(to.First, to.Visible)

		return s.albums.LoadFor(to, s.loadAlbums), true
	case paneTracks:
		s.trackList.ScrollTo(to.First, to.Visible, len(s.tracks))

		return nil, true
	default:
		return nil, true
	}
}

// ScrollSideways moves the focus a column for a sideways step of the wheel over a row, from the
// column under the pointer, as the left and right keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Left or keymap.Right.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the zone is a row of a column.
func (s *State) ScrollSideways(tag any, key string) (tea.Cmd, bool) {
	zone, ok := tag.(rowZone)
	if !ok || s.pickers.Menu() {
		return nil, false
	}

	s.focus = zone.Pane

	return s.Key(key, "")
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

// background returns the Artists view's own menu, for a right click where no row lies: Sort…,
// Source…, Find… and Refresh.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	entries := append([]menu.ContextItem{view.SortEntry()}, view.BrowseEntries()...)

	return view.ContextMenu{Title: title, Entries: entries, Places: nil}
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
			row := area.Row + table.HeaderRows + i
			cv.MarkHover(area.Col, row, area.Width-1, 1, rowZone{Pane: pane, Index: col.First + i})
		}
	}
}
