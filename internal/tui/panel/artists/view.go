// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Artists view layout, from the 120x36 design board.
const (
	// artistsShare is the Artists column's share of the width the columns split. The board
	// splits 91 cells into 26, 30 and 35.
	artistsShare = 26
	// albumsShare is the Albums column's share.
	albumsShare = 30
	// tracksShare is the Tracks column's share.
	tracksShare = 35
	// columnCount is how many columns the view shows.
	columnCount = 3
)

// Titles of the Artists view and of its columns, from the 120x36 design board.
const (
	// title names the Artists view, its panel and its first column.
	title = "Artists"
	// albumsTitle heads the Albums column.
	albumsTitle = "Albums"
	// tracksTitle heads the Tracks column.
	tracksTitle = "Tracks"
)

// Copy of the Artists view's columns while their first rows load.
const (
	// loadingArtists follows style.GlyphLoading while the first page of artists loads.
	loadingArtists = " loading artists"
	// loadingAlbums follows style.GlyphLoading while the first page of an artist's albums loads.
	loadingAlbums = " loading albums"
)

// columnOf describes one column for drawing, with its lines scrolled to show the cursor. The
// column in focus selects its cursor row. The columns left of it keep theirs as the way to the
// focus. The columns right of it show none.
//
// Parameters:
//   - pane: the column.
//   - area: the column's cells.
//   - playing: the current item, or the zero item, which marks the playing track.
//
// Returns:
//   - column.Column: the column.
func (s *State) columnOf(pane pane, area *layout.Rect, playing *queue.Item) column.Column {
	visible := area.Height - table.HeaderRows
	inner, end := area.Col+column.Inset, area.Col+area.Width-column.Inset
	pos := s.visible(pane, visible)
	offset := pos.Offset

	col := column.Column{
		Title: "", Count: "", Loading: "", Cells: nil, Lines: nil, Area: *area, Bar: columnBar{Pane: pane},
		First: offset, Total: 0, Cursor: pos.Cursor - offset, Mark: column.MarkPlain,
	}

	switch {
	case pane == s.focus:
		col.Mark = column.MarkSelected
	case pane < s.focus:
		col.Mark = column.MarkTrail
	default:
		// A column right of the focus shows no cursor.
	}

	switch pane {
	case paneArtists:
		col.Title, col.Count, col.Loading = s.artistsTitle(), s.artists.Count(), loadingArtists
		col.Cells = []column.CellPlace{{Col: inner, Width: end - inner, Kind: column.CellPrimary, AlignRight: false}}
		col.Lines, col.Total = s.artistLines(offset, visible), s.artists.Extent()
	case paneAlbums:
		year := end - table.YearWidth

		col.Title, col.Loading = albumsTitle, loadingAlbums
		col.Cells = []column.CellPlace{
			{Col: inner, Width: year - table.LengthGap - inner, Kind: column.CellPrimary, AlignRight: false},
			{Col: year, Width: table.YearWidth, Kind: column.CellMuted, AlignRight: true},
		}
		col.Count, col.Lines = s.albumLines(offset, visible)
		col.Total = s.albums.Extent()
	default:
		// The numbers are the album detail's. Their column widens for a disc's, such as 2-3, and
		// the title moves right with it.
		numbers := caption.TrackNumbers(s.tracks)
		number := column.NumberWidth

		for _, each := range numbers {
			number = max(number, canvas.Width(each))
		}

		length, title := end-table.LengthWidth, area.Col+column.TitleInset+number-column.NumberWidth

		col.Title, col.Loading = tracksTitle, table.LoadingTracks
		col.Cells = []column.CellPlace{
			{Col: inner, Width: number, Kind: column.CellNumber, AlignRight: true},
			{Col: title, Width: length - table.LengthGap - title, Kind: column.CellPrimary, AlignRight: false},
			{Col: length, Width: table.LengthWidth, Kind: column.CellMuted, AlignRight: true},
		}
		col.Count, col.Lines = s.trackLines(offset, visible, numbers, playing)
		col.Total = len(s.tracks)
	}

	return col
}

// Draw draws the Artists panel. Side by side, it shows the artists of the source, the albums of
// the artist under the artist cursor and the tracks of the album under the album cursor. The top
// border shows the source picker once the view lists a source. While an artist's add runs, its
// progress comes before the picker. The column in focus has the accent header and rule and the
// selection on its cursor row. The columns left of it keep their cursor row on the alternate
// surface, and the columns right of it show no cursor. Drawing changes nothing in the state. It
// only makes sure each cursor row shows. A click on a row selects it in its column, a double-click
// acts on it as enter does, and a click on the source picker opens the source menu, which hangs
// over the panel.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - frame: the playback state, which marks the playing track, and which rows are favorites.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	var menus []style.Segment

	if s.source != "" {
		menus = s.pickers.Segments(s.source, caption.ArtistSortName(s.order.InUse()), area.Width, pal)
	}

	bare := panelOf(s, nil)
	spec := panelOf(s, s.add.AddMenus(area, menus, &bare, pal))
	inside := style.DrawPanel(cv, area, &spec, pal)
	panes := panesOf(&inside)
	divider := pal.Style(theme.Border, theme.Background, false)

	for _, box := range panes[:columnCount-1] {
		for row := box.Row; row < box.Row+box.Height; row++ {
			cv.Text(box.Col+box.Width, row, style.EdgeVertical, divider, 1)
		}
	}

	playing, _ := frame.Playback.NowPlaying()

	for i, box := range panes {
		which := paneArtists + pane(i)
		col := s.columnOf(which, &box, &playing)
		s.markLines(which, &col, frame.Marks)

		column.DrawColumn(cv, &col, pal)
		markColumn(cv, which, &col)

		if which == paneArtists && s.order.Offers(catalog.ArtistName) {
			cv.MarkHover(box.Col+column.Inset, box.Row, canvas.Width(col.Title), 1, nameZone{})
		}
	}

	s.pickers.Draw(cv, area, spec.Menus, pal)
}

// artistsTitle returns the Artists column's title, with an arrow while the artists list by name:
// up while they run from A to Z, down while they run from Z to A.
//
// Returns:
//   - string: the title.
func (s *State) artistsTitle() string {
	switch {
	case s.order.InUse() != catalog.ArtistName:
		return title
	case s.order.Reversed():
		return title + style.GlyphDescending
	default:
		return title + style.GlyphAscending
	}
}

// panelOf describes the Artists panel borders: the title with the artist count, and the source
// picker. The panel has no toolbar and no position counter.
//
// Parameters:
//   - state: the Artists view.
//   - menus: the source picker and its label in a wide panel, or nil before the view lists a
//     source.
//
// Returns:
//   - style.Panel: the panel's title, count and menus.
func panelOf(state *State, menus []style.Segment) style.Panel {
	return style.Panel{
		Title: title, Count: state.artists.Count(), Picked: "", Footer: "", Background: theme.Background,
		Toolbar: nil, Menus: menus, CountCells: 0, Dashes: 0, Focused: true,
	}
}

// panesOf splits the inside of the Artists panel into its columns, with a divider between
// each two. The columns leave the last inside cell free, as the rule below a table header does.
// They leave the last inside row free, as the board does.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - [3]layout.Rect: the three columns, left to right, each from its header down.
func panesOf(inside *layout.Rect) [columnCount]layout.Rect {
	shares := [columnCount]int{artistsShare, albumsShare, tracksShare}
	total := artistsShare + albumsShare + tracksShare
	width := max(inside.Width-1-(columnCount-1), 0)

	var panes [columnCount]layout.Rect

	col, used := inside.Col, 0

	for i, share := range shares {
		cells := width * share / total
		if i == columnCount-1 {
			cells = width - used
		}

		panes[i] = layout.Rect{Col: col, Row: inside.Row, Width: cells, Height: max(inside.Height-1, 0)}

		col, used = col+cells+1, used+cells
	}

	return panes
}
