// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// look is what the Albums panel draws with beside its own state: which albums are favorites, the
// source and sort pickers in the top border, and the covers of the grid's cards.
type look struct {
	// favorites reports which albums are favorites.
	favorites view.Marks
	// cover returns the cover of a card's album, or nil while the placeholder shows.
	cover func(album *catalog.Album) *artwork.Tile
	// menus are the source and sort pickers and their labels in a wide panel. The sort picker is
	// last.
	menus []style.Segment
}

// Albums panel borders, from the 80x24 and 120x36 design boards.
const (
	// title names the Albums view and its panel.
	title = "Albums"
	// countCells is how many cells the album count keeps free in the title: a space and five
	// characters, such as 1,046, as the boards show.
	countCells = 6
)

// Draw draws the Albums panel: the album detail while it shows, or else the list of albums, or the
// grid of their covers while it is on. The top border has the List and Grid buttons and the
// source and sort pickers, and the open menu hangs over the panel under its picker. It changes
// nothing in state: drawing only makes sure the cursor row shows. The panel takes these clicks:
//   - a click on a row or a card selects it, and a double-click opens it.
//   - a click on a button shows the list or the grid.
//   - a click on the title of a column whose order the source offers lists the albums in that
//     order.
//   - a click on a picker opens its menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing album, which albums are favorites, and
//     the covers.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	if s.detail.Showing() {
		s.detail.Draw(cv, area, frame, pal)

		return
	}

	playing, _ := frame.Playback.NowPlaying()
	bg := pal.Theme.Color(theme.Background)
	drawn := look{
		favorites: frame.Marks,
		cover: func(album *catalog.Album) *artwork.Tile {
			return frame.Covers.Cover(album.Source, album.Ref, grid.CardTile(), bg)
		},
		menus: s.pickers.Segments(s.source, s.orderName(), area.Width, pal),
	}

	var spec style.Panel

	if s.grid.On() {
		spec = drawGrid(cv, area, &playing, s, &drawn, pal)
	} else {
		spec = drawList(cv, area, &playing, s, &drawn, pal)
	}

	style.MarkToolbar(cv, area, &spec, []any{toggleZone{Grid: false}, toggleZone{Grid: true}})
	s.pickers.Draw(cv, area, spec.Menus, pal)
}

// ends returns the rows the Albums view's listing shows where it has no album: the loading row,
// which has the source's name, and the row of an empty listing.
//
// Returns:
//   - *Ends: the rows.
func (s *State) ends() *grid.Ends {
	return &grid.Ends{Last: nil, Loading: loadingCopy + s.source, Empty: emptyCopy}
}

// orderName returns the sort picker's text: the order in use, or Favorites only.
//
// Returns:
//   - string: the text.
func (s *State) orderName() string {
	if s.listsFavorites() {
		return caption.FavoritesOnly
	}

	return caption.SortName(s.order.inUse(s.artist))
}

// drawGrid draws the Albums panel with its albums as a grid of cards.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - playing: the current item, or the zero item, which marks the playing album.
//   - state: the Albums view.
//   - look: which albums are favorites, the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawGrid(
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	first, count := state.grid.Span(area.Width, area.Height, state.albums.Cursor(), state.albums.Bound())
	spec := grid.Panel(headOf(look, true), state.albums, area.Width, first, count, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)

	// The grid reads no clock, since its cards do not show the added time.
	build := func(album *catalog.Album) table.Row { return albumRow(album, playing, time.Time{}) }

	grid.DrawCards(cv, area, &inside, &grid.Cards[catalog.Album]{
		Rows: state.albums, Cover: look.cover, Tag: func(index int) any { return cardZone{Index: index} },
		Shown:  grid.Rows(state.albums, first, count, build, state.ends(), pal),
		First:  first,
		Cursor: state.albums.Cursor(),
	}, pal)

	return spec
}

// drawList draws the Albums panel with its visible albums as a table, each marked when it is a
// favorite. It marks the titles of the columns that name an order the source offers.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - playing: the current item, or the zero item, which marks the playing album.
//   - state: the Albums view.
//   - look: which albums are favorites, the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawList(
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := state.albums.Visible(visible)

	spec := grid.Panel(headOf(look, false), state.albums, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	columns := columnsOf(&inside)

	// The favorites list in the order they were favorited, which no column names.
	if !state.listsFavorites() {
		columns = arrowed(columns, state.order.inUse(state.artist), state.order.reversed(state.artist))
	}

	var now time.Time

	// The clock is read once, and only where the added time shows.
	if len(columns) > cellAdded {
		now = state.rt.Now()
	}

	build := func(album *catalog.Album) table.Row {
		row := albumRow(album, playing, now)

		row.Favorite = look.favorites.Album(album)

		return row
	}

	tbl := table.Table{
		Columns:   columns,
		Rows:      grid.Rows(state.albums, pos.Offset, visible, build, state.ends(), pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    table.MutedFrom,
	}

	table.Draw(cv, &inside, &tbl, pal)
	markColumns(cv, inside.Row, tbl.Columns, state.order.all.Menu())
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return rowZone{Index: index} })
	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: table.Gutter(&inside), First: pos.Offset, Visible: visible,
		Total: state.albums.Extent(), Focused: !pal.Blurred,
	}, pal)

	return spec
}

// headOf returns what the Albums panel's top border shows beside its count.
//
// Parameters:
//   - look: the pickers the caller gives.
//   - gridOn: whether the grid shows.
//
// Returns:
//   - *grid.Head: the title, the room the count keeps, the pickers and the active button.
func headOf(look *look, gridOn bool) *grid.Head {
	return &grid.Head{Title: title, Menus: look.menus, CountCells: countCells, Grid: gridOn}
}
