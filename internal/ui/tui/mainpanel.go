// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawMainPanel draws the main panel of the compact and full layouts: the Search view while it
// shows, or else the open view's panel, which is the album detail in place of the Albums panel
// while it is open. Views not built yet show their empty panel.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMainPanel(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	if vw.searching {
		drawSearch(cv, area, vw.search, pal)

		return
	}

	switch vw.tab {
	case tabAlbums:
		if vw.detail != nil {
			drawAlbumDetail(cv, area, vw.detail, st, pal)

			return
		}

		drawAlbums(cv, area, st, vw, pal)
	case tabQueue:
		drawQueue(cv, area, st, vw.queue, pal)
	case tabRadio:
		drawRadio(cv, area, st, vw.radio, pal)
	case tabSources:
		drawSourcesPanel(cv, area, vw.sources, pal)
	case tabArtists, tabTracks:
		drawPanel(cv, area, &panelSpec{
			title: vw.tab.title(), count: "", footer: "", toolbar: nil, menus: nil, background: theme.Background,
			countCells: 0, dashes: 0, focused: true,
		}, pal)
	default:
		// No other views exist.
	}
}

// panelHeight returns the height of the main panel, border included. The compact layout keeps
// the header and the tab strip above it and the player below it, and the full layout keeps the
// header above it and the Now playing panel below it. Both take seven rows.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the panel height.
func panelHeight(height int) int {
	return height - compactTop - compactPlayerRows
}

// listRows returns how many list rows fit in the main panel.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of visible rows.
func listRows(height int) int {
	return panelHeight(height) - borderCells - headerRows
}

// searchRows returns how many lines of results fit inside the Search view's panel, which takes
// the main panel's place.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of lines.
func searchRows(height int) int {
	return panelHeight(height) - borderCells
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

	spec := albumsPanel(vw, area.width, pos.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw, st, &pos, pal)

	drawTable(cv, &inside, &tbl, pal)

	if vw.menu.open {
		drawSourceMenu(cv, area, sourcePickerCol(area, &spec), &vw.menu, pal)
	}
}
