// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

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

// Favorites tells which tracks are favorites, which the playlist detail marks.
type Favorites interface {
	// Track reports whether a track is a favorite.
	Track(track *sources.Track) bool
}

// Look is what the Playlists panel draws with beside the playback state and its own state: which
// tracks of the detail are favorites, the source and sort pickers in the top border, the covers
// of the grid's cards and the cover of the detail's playlist.
type Look struct {
	// Favorites tells which tracks of the detail are favorites.
	Favorites Favorites
	// Cover returns the cover of a grid's card, or nil while the placeholder shows.
	Cover func(playlist *sources.Album) *artwork.Tile
	// DetailCover is the cover of the detail's playlist, or nil while the placeholder shows.
	DetailCover *artwork.Tile
	// Menus are the source and sort pickers of the listing's top border.
	Menus []style.Segment
}

// Draw draws the panel of the Playlists view: the playlist detail while it is open, and otherwise
// the grid while it is on, or the list, with the list and grid toggle in the top border. It
// changes nothing in the state: the update loop keeps the scroll position, and drawing only makes
// sure the cursor row shows. A click on a row or a card selects it, a double-click opens it, and
// a click on the toggle shows the list or the grid.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing playlist or track.
//   - state: the view.
//   - look: the favorites, the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the listing's panel as drawn, whose menus hold the pickers.
//   - bool: whether the listing shows, rather than the detail.
func Draw(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, look *Look, pal *style.Palette,
) (style.Panel, bool) {
	if state.detail != nil {
		drawDetail(cv, area, state.detail, st, look, pal)

		return style.Panel{
			Title: "", Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil, CountCells: 0,
			Dashes: 0, Focused: false,
		}, false
	}

	playing, _ := st.NowPlaying()

	var spec style.Panel

	if state.grid.On() {
		spec = drawGrid(cv, area, &playing, state, look, pal)
	} else {
		spec = drawList(cv, area, &playing, state, look, pal)
	}

	style.MarkToolbar(cv, area, &spec, []any{ToggleZone{Grid: false}, ToggleZone{Grid: true}})

	return spec, true
}

// drawList draws the Playlists panel with its visible playlists as a table.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - state: the view.
//   - look: the pickers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawList(
	cv *canvas.Canvas, area *layout.Rect, playing *playback.Item, state *State, look *Look, pal *style.Palette,
) style.Panel {
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := paging.Position{
		Cursor: state.list.Cursor,
		Offset: paging.Scrolled(state.list.Offset, state.list.Cursor, visible, state.playlists.Bound()),
	}

	spec := albumsview.Panel(head(look, false), state.playlists, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *sources.Album) table.Row { return playlistRow(playlist, playing) }

	tbl := table.Table{
		Columns:   columnsOf(&inside, state.key),
		Rows:      albumsview.Rows(state.playlists, pos.Offset, visible, build, ends(state), pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    table.MutedFrom,
	}

	table.Draw(cv, &inside, &tbl, pal)
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return RowZone{Index: index} })

	return spec
}

// drawGrid draws the Playlists panel with its playlists as a grid of cards, each with its title,
// its owner and its count with its noun.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - state: the view.
//   - look: the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawGrid(
	cv *canvas.Canvas, area *layout.Rect, playing *playback.Item, state *State, look *Look, pal *style.Palette,
) style.Panel {
	first, count := state.grid.Span(area.Width, area.Height, state.list.Cursor, state.playlists.Bound())
	spec := albumsview.Panel(head(look, true), state.playlists, area.Width, first, count, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *sources.Album) table.Row { return cardRow(playlist, playing) }

	albumsview.DrawCards(cv, area, &inside, &albumsview.Cards{
		Rows:   state.playlists,
		Cover:  look.Cover,
		Tag:    func(index int) any { return CardZone{Index: index} },
		Shown:  albumsview.Rows(state.playlists, first, count, build, ends(state), pal),
		First:  first,
		Cursor: state.list.Cursor,
	}, pal)

	return spec
}

// head returns what the Playlists panel's top border shows beside its count: Playlists and the
// pickers the caller built.
//
// Parameters:
//   - look: the pickers.
//   - grid: whether the grid shows.
//
// Returns:
//   - *albumsview.Head: the title, the room the count keeps, the pickers and the active button.
func head(look *Look, grid bool) *albumsview.Head {
	return &albumsview.Head{Title: Title, Menus: look.Menus, CountCells: countCells, Grid: grid}
}

// ends returns the rows the view's listing shows where it holds no playlist: the loading row,
// which names the source, the row of a listing that holds none, and the row that creates a
// playlist after the last of gofi's own.
//
// Parameters:
//   - state: the view.
//
// Returns:
//   - *albumsview.Ends: the rows.
func ends(state *State) *albumsview.Ends {
	rows := albumsview.Ends{Last: nil, Loading: loadingCopy + state.source, Empty: noPlaylistsCopy}

	if state.creates {
		row := newPlaylistRow()

		rows.Last = &row
	}

	return &rows
}
