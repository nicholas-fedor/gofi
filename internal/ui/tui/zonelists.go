// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// albumRowZone is a row of the Albums list.
type albumRowZone struct {
	// index is the album's place in the listing.
	index int
}

// gridCardZone is a card of the Albums grid.
type gridCardZone struct {
	// index is the album's place in the listing.
	index int
}

// detailRowZone is a track row of the album detail.
type detailRowZone struct {
	// index is the track's place on the album.
	index int
}

// trackRowZone is a row of the Tracks view.
type trackRowZone struct {
	// index is the track's place in the listing.
	index int
}

// artistsRowZone is a row of a column of the Artists view.
type artistsRowZone struct {
	// pane is the column.
	pane artistsPane
	// index is the row's place in the column's listing.
	index int
}

// The list rows take clicks, double-clicks and the wheel.
var (
	_ clicker  = albumRowZone{index: 0}
	_ opener   = albumRowZone{index: 0}
	_ scroller = albumRowZone{index: 0}
	_ clicker  = gridCardZone{index: 0}
	_ opener   = gridCardZone{index: 0}
	_ scroller = gridCardZone{index: 0}
	_ clicker  = detailRowZone{index: 0}
	_ opener   = detailRowZone{index: 0}
	_ scroller = detailRowZone{index: 0}
	_ clicker  = trackRowZone{index: 0}
	_ opener   = trackRowZone{index: 0}
	_ scroller = trackRowZone{index: 0}
	_ clicker  = artistsRowZone{pane: 0, index: 0}
	_ opener   = artistsRowZone{pane: 0, index: 0}
	_ scroller = artistsRowZone{pane: 0, index: 0}
)

// click selects the album.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the albums the list may now show, or nil.
func (z albumRowZone) click(model *Model) tea.Cmd {
	sh := model.view.openShelf()

	sh.albumList.point(z.index, listRows(model.height), sh.albums.bound())
	sh.follow(listRows(model.height))

	return model.loadShelf()
}

// open opens the album's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil.
func (z albumRowZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openShelfDetail())
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: the commands for the albums the list may now show, or nil.
func (albumRowZone) scroll(model *Model, key string) tea.Cmd {
	if model.view.tab == tabPlaylists {
		return model.playlistKey(key)
	}

	return model.albumKey(key)
}

// click selects the album.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (z gridCardZone) click(model *Model) tea.Cmd {
	sh := model.view.openShelf()

	return sh.grid.point(sh.albums, &sh.albumList, z.index)
}

// open opens the album's detail, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil.
func (z gridCardZone) open(model *Model) tea.Cmd {
	return tea.Batch(z.click(model), model.openShelfDetail())
}

// scroll moves the cursor a card row up or down, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (gridCardZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.gridKey(key)

	return cmd
}

// click selects the track.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z detailRowZone) click(model *Model) tea.Cmd {
	if detail := model.view.openShelf().detail; detail != nil {
		detail.pos.point(z.index, detail.rows, len(detail.tracks))
	}

	return nil
}

// open plays the album from the track, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
func (z detailRowZone) open(model *Model) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil {
		return nil
	}

	z.click(model)

	return detail.play()
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: nil.
func (detailRowZone) scroll(model *Model, key string) tea.Cmd {
	detail := model.view.openShelf().detail
	if detail == nil {
		return nil
	}

	cmd, _ := detail.key(key)

	return cmd
}

// click selects the track.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
func (z trackRowZone) click(model *Model) tea.Cmd {
	tracks := model.view.tracks

	tracks.pos.point(z.index, tracks.rows, tracks.tracks.bound())
	tracks.follow()

	return tracks.load()
}

// open plays the track, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
func (z trackRowZone) open(model *Model) tea.Cmd {
	load := z.click(model)
	play, _ := model.view.tracks.key(enterKey)

	return tea.Batch(load, play)
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: the commands for the tracks the list may now show, or nil.
func (trackRowZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.view.tracks.key(key)

	return cmd
}

// click moves the focus to the column and selects the row, which lists what the row holds in
// the next column, as moving the cursor there does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (z artistsRowZone) click(model *Model) tea.Cmd {
	return model.view.artists.point(z.pane, z.index)
}

// open acts on the row as enter does: it moves into an artist's albums, and plays an album or
// an album from a track.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
func (z artistsRowZone) open(model *Model) tea.Cmd {
	pick := z.click(model)

	return tea.Batch(pick, model.view.artists.act(enterKey))
}

// scroll moves the focus to the column and its cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: upKey or downKey.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (z artistsRowZone) scroll(model *Model, key string) tea.Cmd {
	model.view.artists.focus = z.pane

	return model.view.artists.move(key)
}

// point puts the cursor on a row that a click picked, keeping the rows that show where they are.
//
// Parameters:
//   - index: the row.
//   - rows: how many rows show.
//   - count: how many rows there are.
func (l *list) point(index, rows, count int) {
	l.offset = scrolled(l.offset, l.cursor, rows, count)
	l.cursor = index
	l.offset = scrolled(l.offset, index, rows, count)
}

// point puts the cursor on a card that a click picked, keeping the card rows that show where
// they are.
//
// Parameters:
//   - albums: the albums the grid shows.
//   - pos: the cursor the list and the grid share.
//   - index: the card.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (g *albumGrid) point(albums *window[sources.Album], pos *list, index int) tea.Cmd {
	rows := cardRows(albums.bound(), g.size.cols)

	g.top = scrolled(g.top, pos.cursor/g.size.cols, g.size.rows, rows)
	pos.cursor = index
	g.top = scrolled(g.top, index/g.size.cols, g.size.rows, rows)

	return g.load(albums, index)
}

// point moves the focus to a column and puts its cursor on a row that a click picked, then asks
// for the pages the column may now show and picks the row, as move does.
//
// Parameters:
//   - pane: the column.
//   - index: the row.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (s *artistsState) point(pane artistsPane, index int) tea.Cmd {
	s.focus = pane

	switch pane {
	case artistsPaneArtists:
		s.artistList.point(index, s.rows, s.count(pane))

		return tea.Batch(s.loadArtists(), s.pickArtist())
	case artistsPaneAlbums:
		s.albumList.point(index, s.rows, s.count(pane))

		return tea.Batch(s.loadAlbums(), s.pickAlbum())
	case artistsPaneTracks:
		s.trackList.point(index, s.rows, s.count(pane))

		return nil
	default:
		return nil
	}
}

// markArtistsColumn marks the rows of a column of the Artists view. Notes, such as a loading
// line, get no zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - pane: the column.
//   - col: the column as drawn.
func markArtistsColumn(cv *canvas.Canvas, pane artistsPane, col *artistsColumn) {
	area := &col.area

	for i := range min(len(col.lines), area.height-headerRows) {
		if col.lines[i].gap == artistsNoGap {
			cv.Mark(area.col, area.row+headerRows+i, area.width, 1, artistsRowZone{pane: pane, index: col.first + i})
		}
	}
}
