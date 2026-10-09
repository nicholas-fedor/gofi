// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Compact layout geometry, from the 80x24 design board.
const (
	// compactTop is the first row of the main panel, below the header and the tab strip.
	compactTop = 2
	// compactPlayerRows is the player area: the divider, the info block and the progress row.
	compactPlayerRows = 1 + blockRows + 1
	// compactShift moves the controls this far left of the center column, so the controls and
	// the volume after them balance against the Next block.
	compactShift = 3
)

// drawCompact draws the compact layout: the header, the tab strip, the open tab's panel and
// the player.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, st *playback.State, vw *view, pal *palette) {
	width, height := cv.Width(), cv.Height()

	drawHeader(cv, []string{vw.tab.title()}, pal)
	drawTabs(cv, 1, vw.tab, pal)

	area := rect{col: 0, row: compactTop, width: width, height: height - compactTop - compactPlayerRows}

	switch vw.tab {
	case tabAlbums:
		drawAlbums(cv, &area, st, vw, pal)
	case tabArtists, tabTracks, tabQueue, tabRadio, tabSources:
		drawPanel(cv, &area, &panelSpec{
			title: vw.tab.title(), count: "", footer: "", toolbar: nil, menus: nil, countCells: 0, focused: true,
		}, pal)
	default:
		// No other tabs exist.
	}

	drawCompactPlayer(cv, height-compactPlayerRows, st, pal)
}

// compactListRows returns how many list rows fit in the compact layout's panel.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of visible rows.
func compactListRows(height int) int {
	return height - compactTop - compactPlayerRows - borderCells - headerRows
}

// drawAlbums draws the Albums panel and its visible rows, and the source menu above them while it
// is open. It changes nothing in vw: the update loop keeps the scroll position, and drawing only
// makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state, which holds the albums, the name of their source, the cursor and the
//     source menu.
//   - pal: the styles to draw with.
func drawAlbums(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	visible := area.height - borderCells - headerRows
	pos := list{cursor: vw.albumList.cursor, offset: scrolled(vw.albumList.offset, vw.albumList.cursor, visible)}

	spec := albumsPanel(vw, pos.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw, st, &pos, pal)

	drawTable(cv, &inside, &tbl, pal)

	if vw.menu.open {
		drawSourceMenu(cv, area, menusCol(area, spec.menus), &vw.menu, pal)
	}
}

// drawCompactPlayer draws the divider and the player rows from row down, with the next track
// mirrored on the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the divider row.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawCompactPlayer(cv *canvas.Canvas, row int, st *playback.State, pal *palette) {
	width := cv.Width()
	inset := playerInset(width)
	surface := paletteOn(pal.theme, theme.Surface)

	cv.Fill(0, row, width, compactPlayerRows, surface.base)
	drawDivider(cv, row, &surface)

	free := drawBlockPlayer(cv, row+1, width/halves-compactShift, inset, st, &surface)

	next, ok := nextItem(st)
	if !ok {
		return
	}

	drawNextLabel(cv, row, &surface)
	drawNextBlock(cv, free, width-inset, row+1, &next, &surface)
}
