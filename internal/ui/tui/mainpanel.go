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
// view's panel, with the add source menu over the Sources panel while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMainPanel(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	if covers(vw) {
		drawCover(cv, area, st, vw, pal)

		return
	}

	switch vw.tab {
	case tabAlbums:
		drawAlbumsTab(cv, area, st, vw, pal)
	case tabArtists:
		drawArtists(cv, area, st, vw.artists, &vw.menu, pal)
	case tabTracks:
		drawTracks(cv, area, st, vw.tracks, &vw.menu, pal)
	case tabQueue:
		drawQueue(cv, area, st, vw.queue, pal)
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
		drawSearch(cv, area, vw.search, pal)
	case vw.nowPlaying.open:
		cover := vw.artwork.playing(st, nowViewTile(), pal.theme.Color(theme.Background))
		from := nowViewSources{scrobble: &vw.scrobble.report, lineup: vw.lineup, output: vw.nowPlaying.output}

		drawNowPlayingView(cv, area, st, &from, cover, pal)
	default:
		drawSettings(cv, area, vw.settings, pal)
	}
}

// drawAlbumsTab draws the panel of the Albums tab: the album detail while it is open, and
// otherwise the album grid while it is on, or the album list.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album or track.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawAlbumsTab(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	switch {
	case vw.detail != nil:
		album := &vw.detail.album
		cover := vw.artwork.tile(album.Source, album.Ref, detailTile(), pal.theme.Color(theme.Background))

		drawAlbumDetail(cv, area, vw.detail, st, cover, pal)
	case vw.grid.on:
		drawAlbumGrid(cv, area, st, vw, &vw.grid, pal)
	default:
		drawAlbums(cv, area, st, vw, pal)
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

// drawAlbums draws the Albums panel and its visible rows, and the source or sort menu above them
// while it is open. It changes nothing in vw: the update loop keeps the scroll position, and drawing only
// makes sure the cursor row shows. A click on a row selects it, a double-click opens it, and a
// click on the title of a column that names an order lists the albums in that order. The
// playlists' columns name no order.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state, which holds the albums, the name of their source, the cursor and the
//     menus.
//   - pal: the styles to draw with.
func drawAlbums(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	visible := area.height - borderCells - headerRows
	pos := list{
		cursor: vw.albumList.cursor,
		offset: scrolled(vw.albumList.offset, vw.albumList.cursor, visible, vw.albums.bound()),
	}

	spec := albumsPanel(vw, area.width, pos.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw, st, &pos, pal)

	drawTable(cv, &inside, &tbl, pal)
	markAlbumsBorder(cv, area, &spec)

	if !vw.playlists {
		markColumns(cv, inside.row, tbl.columns, vw.sort.orders)
	}

	markTableRows(cv, &inside, &tbl, pos.offset, func(index int) any { return albumRowZone{index: index} })
	drawAlbumMenus(cv, area, &spec, vw, pal)
}
