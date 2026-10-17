// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawMainPanel draws the main panel of the compact and full layouts: the Search view, the Now
// playing view or the Settings view while it shows in place of the open tab, or else the open
// view's panel, with the add source menu over the Sources panel while it is open, and the Add to
// playlist menu over the view while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMainPanel(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	if vw.addTo.open {
		defer drawAddToMenu(cv, area, &vw.addTo, pal)
	}

	if tabHidden(vw) {
		drawCover(cv, area, st, vw, pal)

		return
	}

	drawTabPanel(cv, area, st, vw, pal)
}

// drawTabPanel draws the panel of the open tab, with the add source menu over the Sources panel
// while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks what plays.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawTabPanel(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	switch vw.tab {
	case tabAlbums:
		drawAlbumsTab(cv, area, st, vw, &vw.shelf, pal)
	case tabPlaylists:
		drawAlbumsTab(cv, area, st, vw, &vw.lists.shelf, pal)
	case tabArtists:
		drawArtists(cv, area, st, vw.artists, &vw.menu, &vw.marks, pal)
	case tabTracks:
		drawTracks(cv, area, st, vw, pal)
	case tabQueue:
		drawQueue(cv, area, st, vw.queue, &vw.marks, pal)
	case tabRadio:
		drawRadio(cv, area, st, vw.radio, pal)
	case tabSources:
		drawSourcesPanel(cv, area, vw.sources, pal)
		drawAddMenu(cv, area, &vw.adding, pal)
	default:
		// No other views exist.
	}
}

// drawCover draws the view that shows in place of the open tab: the empty Library panel the
// first run's Welcome dialog shows over, or the Search, the Now playing or the Settings view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which the Now playing view shows.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCover(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	switch {
	case vw.welcome != nil:
		drawPanel(cv, area, &panelSpec{
			title: sidebarTitle, count: "", footer: "", background: theme.Background, toolbar: nil, menus: nil,
			countCells: 0, dashes: 0, focused: false,
		}, pal)
	case vw.searching:
		drawSearch(cv, area, vw.search, &vw.marks, pal)
	case vw.nowPlaying.open:
		cover := vw.artwork.playing(st, nowViewTile(), pal.theme.Color(theme.Background))
		from := nowViewSources{scrobble: &vw.scrobble.report, lineup: vw.lineup, output: vw.nowPlaying.output}

		drawNowPlayingView(cv, area, st, &from, cover, pal)
	default:
		drawSettings(cv, area, vw.settings, pal)
	}
}

// drawAlbumsTab draws the panel of the Albums tab or the Playlists view: the detail while it is
// open, and otherwise the grid while it is on, or the list.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album or track.
//   - vw: the TUI state.
//   - sh: the shelf of the open view.
//   - pal: the styles to draw with.
func drawAlbumsTab(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, sh *shelf, pal *palette) {
	switch {
	case sh.detail != nil:
		album := &sh.detail.album
		cover := vw.artwork.tile(album.Source, album.Ref, detailTile(), pal.theme.Color(theme.Background))

		drawAlbumDetail(cv, area, sh.detail, st, cover, &vw.marks, pal)
	case sh.grid.on:
		drawAlbumGrid(cv, area, st, vw, sh, pal)
	default:
		drawAlbums(cv, area, st, vw, sh, pal)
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

// drawAlbums draws the Albums or the Playlists panel and its visible rows, and the source or sort
// menu above them while it is open. It changes nothing in vw: the update loop keeps the scroll
// position, and drawing only makes sure the cursor row shows. A click on a row selects it, a
// double-click opens it, and a click on the title of a column that names an order lists the
// albums in that order. The playlists' columns name no order.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state, which holds the menus.
//   - sh: the shelf, which holds the rows, the name of their source and the cursor.
//   - pal: the styles to draw with.
func drawAlbums(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, sh *shelf, pal *palette) {
	visible := area.height - borderCells - headerRows
	pos := list{
		cursor: sh.albumList.cursor,
		offset: scrolled(sh.albumList.offset, sh.albumList.cursor, visible, sh.albums.bound()),
	}

	spec := albumsPanel(vw, sh, area.width, pos.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw, sh, st, &pos, pal)

	drawTable(cv, &inside, &tbl, pal)
	markAlbumsBorder(cv, area, &spec)

	if !sh.playlists {
		markColumns(cv, inside.row, tbl.columns, vw.sort.orders)
	}

	markTableRows(cv, &inside, &tbl, pos.offset, func(index int) any { return albumRowZone{index: index} })
	drawAlbumMenus(cv, area, &spec, vw, pal)
}
