// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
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
func drawMainPanel(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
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
func drawTabPanel(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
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
func drawCover(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	switch {
	case vw.welcome != nil:
		style.DrawPanel(cv, area, &style.Panel{
			Title: sidebarTitle, Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
			CountCells: 0, Dashes: 0, Focused: false,
		}, pal)
	case vw.searching:
		drawSearch(cv, area, vw.search, &vw.marks, pal)
	case vw.nowPlaying.open:
		cover := vw.artwork.Playing(st, nowViewTile(), pal.Theme.Color(theme.Background))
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
func drawAlbumsTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, sh *shelf, pal *style.Palette) {
	switch {
	case sh.detail != nil:
		album := &sh.detail.album
		cover := vw.artwork.Cover(album.Source, album.Ref, detailTile(), pal.Theme.Color(theme.Background))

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
	return panelHeight(height) - style.BorderCells - table.HeaderRows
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
	return panelHeight(height) - style.BorderCells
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
func drawAlbums(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, sh *shelf, pal *style.Palette) {
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := paging.Position{
		Cursor: sh.albumList.Cursor,
		Offset: paging.Scrolled(sh.albumList.Offset, sh.albumList.Cursor, visible, sh.albums.Bound()),
	}

	spec := albumsPanel(vw, sh, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	tbl := albumTable(&inside, vw, sh, st, &pos, pal)

	table.Draw(cv, &inside, &tbl, pal)
	markAlbumsBorder(cv, area, &spec)

	if !sh.playlists {
		markColumns(cv, inside.Row, tbl.Columns, vw.sort.orders)
	}

	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return albumRowZone{index: index} })
	drawAlbumMenus(cv, area, &spec, vw, pal)
}

// mainPanelRect returns where the main panel goes, border included: below the header and the tab
// strip across the window in the compact layout, and below the header right of the sidebar in
// the full layout.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the main panel.
func mainPanelRect(width, height int) layout.Rect {
	if layout.For(width, height) != layout.Full {
		return layout.Rect{Col: 0, Row: compactTop, Width: width, Height: panelHeight(height)}
	}

	return layout.Rect{
		Col: sidebarWidth, Row: fullTop, Width: mainPanelWidth(width, height), Height: panelHeight(height),
	}
}

// mainPanelWidth returns the width of the main panel, border included: the whole window in the
// compact layout, and in the full layout the window less the sidebar, and less the Up next panel
// where it shows.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - int: the panel width.
func mainPanelWidth(width, height int) int {
	if layout.For(width, height) != layout.Full {
		return width
	}

	main := width - sidebarWidth
	if layout.ShowsUpNext(width, height) {
		main -= upNextWidth
	}

	return main
}
