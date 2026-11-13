// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// look is what the Playlists panel draws with beside the playback state and its own state: which
// tracks of the detail are favorites, the source and sort pickers in the top border, the covers
// of the grid's cards and the cover of the detail's playlist.
type look struct {
	// favorites tells which tracks of the detail are favorites.
	favorites view.Marks
	// cover returns the cover of a grid's card, or nil while the placeholder shows.
	cover func(playlist *catalog.Album) *artwork.Tile
	// detailCover is the cover of the detail's playlist, or nil while the placeholder shows.
	detailCover *artwork.Tile
	// menus are the source and sort pickers of the listing's top border.
	menus []style.Segment
}

// Draw draws the panel of the Playlists view. It draws the playlist detail while it is open.
// Otherwise it draws the grid while it is on, or the list, with the list and grid toggle and the
// source and sort pickers in the top border, and the open source menu over the panel. It changes
// nothing in the state: the update loop keeps the scroll position, and drawing only makes sure
// the cursor row shows. A click on a row or a card selects it and a double-click opens it. A click
// on the toggle shows the list or the grid, and one on the source picker opens the source menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing playlist or track, which tracks are
//     favorites, and the covers.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	bg := pal.Theme.Color(theme.Background)
	drawn := look{
		favorites: frame.Marks,
		cover: func(album *catalog.Album) *artwork.Tile {
			return frame.Covers.Cover(album.Source, album.Ref, grid.CardTile(), bg)
		},
		detailCover: nil,
		menus:       s.pickers.Segments(s.source, caption.SortName(catalog.SortAdded), area.Width, pal),
	}

	if s.detail != nil {
		album := &s.detail.album

		drawn.detailCover = frame.Covers.Cover(album.Source, album.Ref, detail.Tile(), bg)
	}

	if spec, listed := s.panel(cv, area, frame.Playback, &drawn, pal); listed {
		s.pickers.Draw(cv, area, spec.Menus, pal)
	}
}

// panel draws the playlist detail while it is open, or else the listing as the grid while it is
// on or the list, with the list and grid toggle in its top border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing playlist or track.
//   - drawn: the favorites, the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the listing's panel as drawn, whose menus hold the pickers.
//   - bool: whether the listing shows, rather than the detail.
func (s *State) panel(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, drawn *look, pal *style.Palette,
) (style.Panel, bool) {
	if s.detail != nil {
		drawDetail(cv, area, s.detail, st, drawn, pal)

		return style.Panel{
			Title: "", Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil, CountCells: 0,
			Dashes: 0, Focused: false,
		}, false
	}

	playing, _ := st.NowPlaying()

	var spec style.Panel

	if s.grid.On() {
		spec = drawGrid(cv, area, &playing, s, drawn, pal)
	} else {
		spec = drawList(cv, area, &playing, s, drawn, pal)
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
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := state.playlists.Visible(visible)

	spec := grid.Panel(head(look, false), state.playlists, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *catalog.Album) table.Row { return playlistRow(playlist, playing) }

	tbl := table.Table{
		Columns:   columnsOf(&inside, state.key),
		Rows:      grid.Rows(state.playlists, pos.Offset, visible, build, ends(state), pal),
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
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	first, count := state.grid.Span(area.Width, area.Height, state.playlists.Cursor(), state.playlists.Bound())
	spec := grid.Panel(head(look, true), state.playlists, area.Width, first, count, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *catalog.Album) table.Row { return cardRow(playlist, playing) }

	grid.DrawCards(cv, area, &inside, &grid.Cards{
		Rows:   state.playlists,
		Cover:  look.cover,
		Tag:    func(index int) any { return CardZone{Index: index} },
		Shown:  grid.Rows(state.playlists, first, count, build, ends(state), pal),
		First:  first,
		Cursor: state.playlists.Cursor(),
	}, pal)

	return spec
}

// head returns what the Playlists panel's top border shows beside its count: Playlists and the
// pickers the caller built.
//
// Parameters:
//   - look: the pickers.
//   - gridOn: whether the grid shows.
//
// Returns:
//   - *grid.Head: the title, the room the count keeps, the pickers and the active button.
func head(look *look, gridOn bool) *grid.Head {
	return &grid.Head{Title: Title, Menus: look.menus, CountCells: countCells, Grid: gridOn}
}

// ends returns the rows the view's listing shows where it holds no playlist. They are the loading
// row, which names the source, and the row of a listing that holds none. The row that creates a
// playlist after the last of gofi's own is one too.
//
// Parameters:
//   - state: the view.
//
// Returns:
//   - *albumsview.Ends: the rows.
func ends(state *State) *grid.Ends {
	rows := grid.Ends{Last: nil, Loading: loadingCopy + state.source, Empty: noPlaylistsCopy}

	if state.creates {
		row := newPlaylistRow()

		rows.Last = &row
	}

	return &rows
}
