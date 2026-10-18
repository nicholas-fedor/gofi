// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// drawPlaylistsTab draws the panel of the Playlists view: the playlist detail while it is open,
// and otherwise the grid while it is on, or the list, with the source menu over it while it is
// open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing playlist or track.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawPlaylistsTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	if vw.lists.detail != nil {
		drawPlaylistDetailTab(cv, area, st, vw, pal)

		return
	}

	playing, _ := st.NowPlaying()

	var spec style.Panel

	if vw.lists.grid.On() {
		spec = drawPlaylistGrid(cv, area, &playing, vw, pal)
	} else {
		spec = drawPlaylists(cv, area, &playing, vw, pal)
	}

	style.MarkToolbar(cv, area, &spec, []any{playlistToggleZone{grid: false}, playlistToggleZone{grid: true}})
	markPickers(cv, area, &spec)
	drawListMenus(cv, area, &spec, albumNames(vw.albums), vw, pal)
}

// drawPlaylists draws the Playlists panel with its visible playlists as a table. It changes
// nothing in vw: the update loop keeps the scroll position, and drawing only makes sure the cursor
// row shows. A click on a row selects it, and a double-click opens it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - vw: the TUI state, which holds the view and the menus.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawPlaylists(
	cv *canvas.Canvas, area *layout.Rect, playing *playback.Item, vw *view, pal *style.Palette,
) style.Panel {
	lists := vw.lists
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := paging.Position{
		Cursor: lists.list.Cursor,
		Offset: paging.Scrolled(lists.list.Offset, lists.list.Cursor, visible, lists.playlists.Bound()),
	}

	head := playlistsHead(vw, area.Width, false, pal)
	spec := albumsview.Panel(head, lists.playlists, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *sources.Album) table.Row { return playlistRow(playlist, playing) }

	tbl := table.Table{
		Columns:   playlistColumns(&inside, lists.key),
		Rows:      albumsview.Rows(lists.playlists, pos.Offset, visible, build, playlistEnds(lists), pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    table.MutedFrom,
	}

	table.Draw(cv, &inside, &tbl, pal)
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return playlistRowZone{index: index} })

	return spec
}

// drawPlaylistGrid draws the Playlists panel with its playlists as a grid of cards, each with its
// title, its owner and its count with its noun.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - vw: the TUI state, which holds the view, the menus and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawPlaylistGrid(
	cv *canvas.Canvas, area *layout.Rect, playing *playback.Item, vw *view, pal *style.Palette,
) style.Panel {
	lists := vw.lists
	first, count := lists.grid.Span(area.Width, area.Height, lists.list.Cursor, lists.playlists.Bound())
	spec := albumsview.Panel(playlistsHead(vw, area.Width, true, pal), lists.playlists, area.Width, first, count, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *sources.Album) table.Row { return playlistCardRow(playlist, playing) }
	bg := pal.Theme.Color(theme.Background)

	albumsview.DrawCards(cv, area, &inside, &albumsview.Cards{
		Rows: lists.playlists,
		Cover: func(album *sources.Album) *artwork.Tile {
			return vw.artwork.Cover(album.Source, album.Ref, albumsview.CardTile(), bg)
		},
		Tag:    func(index int) any { return playlistCardZone{index: index} },
		Shown:  albumsview.Rows(lists.playlists, first, count, build, playlistEnds(lists), pal),
		First:  first,
		Cursor: lists.list.Cursor,
	}, pal)

	return spec
}

// playlistsHead returns what the Playlists panel's top border shows beside its count: Playlists,
// the source picker, and the sort picker, which names the one order playlists list in, the order
// their source keeps them in, with their names in a wide panel.
//
// Parameters:
//   - vw: the TUI state, which holds the view and the source menu.
//   - width: the width of the panel, including its border.
//   - grid: whether the grid shows.
//   - pal: the styles to draw with.
//
// Returns:
//   - *albumsview.Head: the title, the room the count keeps, the pickers and the active button.
func playlistsHead(vw *view, width int, grid bool, pal *style.Palette) *albumsview.Head {
	order := style.Segment{
		Style: pal.Style(theme.TextMuted, theme.Background, false), Text: sortName(sources.SortAdded) + style.MenuArrow,
	}

	return &albumsview.Head{
		Title: playlistsTitle, Menus: listMenus(sourcePicker(vw.lists.source, &vw.menu, pal), order, width, pal),
		CountCells: playlistCountCells, Grid: grid,
	}
}

// playlistEnds returns the rows the Playlists view's listing shows where it holds no playlist: the
// loading row, which names the source, the row of a listing that holds none, and the row that
// creates a playlist after the last of gofi's own.
//
// Parameters:
//   - lists: the Playlists view's state.
//
// Returns:
//   - *albumsview.Ends: the rows.
func playlistEnds(lists *playlistsState) *albumsview.Ends {
	ends := albumsview.Ends{Last: nil, Loading: loadingPlaylistsCopy + lists.source, Empty: noPlaylistsCopy}

	if lists.creates {
		row := newPlaylistRow()

		ends.Last = &row
	}

	return &ends
}
