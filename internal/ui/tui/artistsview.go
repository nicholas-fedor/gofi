// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// artistsCellKind is how a value of a row is drawn.
type artistsCellKind int

// artistsHighlight is how a row of a column stands out.
type artistsHighlight int

// artistsGap is why a line of a column holds no row.
type artistsGap int

// artistsCell is where one value of a row goes in a column of the Artists view, and how it is
// drawn.
type artistsCell struct {
	// col is the first cell of the value.
	col int
	// width is the most cells the value takes.
	width int
	// kind is how the value is drawn.
	kind artistsCellKind
	// alignRight right-aligns the value within width.
	alignRight bool
}

// artistsLine is one line of a column: a loaded row, a row still loading, or a note in place of
// the rows that did not load.
type artistsLine struct {
	// cells are the row's values, in the order of the column's cells.
	cells []string
	// gap is the note the line shows in place of a row, or artistsNoGap for a row. A line with a
	// note never takes the cursor highlight.
	gap artistsGap
	// playing marks the track being heard.
	playing bool
	// pending marks a row that is still loading.
	pending bool
	// favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while
	// it shows no playing marker.
	favorite bool
}

// artistsColumn is what drawing one column of the Artists view needs.
type artistsColumn struct {
	// title is the header text.
	title string
	// count follows the header at the right of the column.
	count string
	// loading says what loads while the column's first rows load, such as artistsLoadingArtists.
	loading string
	// cells place the values of each row.
	cells []artistsCell
	// lines are the visible lines, from the top one down.
	lines []artistsLine
	// area holds the column's cells, from its header down to the last row its divider reaches.
	area layout.Rect
	// first is the place in the column's listing of the row the first line shows.
	first int
	// cursor is the position of the cursor row in lines, which may fall outside them.
	cursor int
	// mark is how the cursor row stands out, or artistsPlain for no cursor.
	mark artistsHighlight
}

// How the values of a row are drawn.
const (
	// artistsCellPrimary is a name or a title.
	artistsCellPrimary artistsCellKind = iota + 1
	// artistsCellNumber is a track number, which takes the playing color with the title.
	artistsCellNumber
	// artistsCellMuted is a year or a length, which is muted as in the Albums and Tracks tables.
	artistsCellMuted
)

// How a row stands out.
const (
	// artistsPlain is a row away from the cursor, or the cursor row of a column right of the
	// focus, which previews the row picked to its left.
	artistsPlain artistsHighlight = iota + 1
	// artistsTrail is the cursor row of a column left of the focus, the way to the focus.
	artistsTrail
	// artistsSelected is the cursor row of the column in focus.
	artistsSelected
)

// Notes a line shows in place of a row.
const (
	// artistsNoGap is a line that holds a row.
	artistsNoGap artistsGap = iota
	// artistsGapLoading says the column's first rows are loading.
	artistsGapLoading
	// artistsGapFailed says the rows from the line on failed to load.
	artistsGapFailed
	// artistsGapUnlisted says the source cannot list its artists.
	artistsGapUnlisted
	// artistsGapEmpty says the source has no artists.
	artistsGapEmpty
)

// Artists view layout, from the 120x36 design board.
const (
	// artistsArtistsShare is the Artists column's share of the width the columns split. The board
	// splits 91 cells into 26, 30 and 35.
	artistsArtistsShare = 26
	// artistsAlbumsShare is the Albums column's share.
	artistsAlbumsShare = 30
	// artistsTracksShare is the Tracks column's share.
	artistsTracksShare = 35
	// artistsColumns is how many columns the view shows.
	artistsColumns = 3
	// artistsInset is how far a column's text keeps from its left and right edges.
	artistsInset = 1
	// artistsNumberWidth is the width of the track number, after the playing marker.
	artistsNumberWidth = 2
	// artistsTitleInset is where the track title starts in the Tracks column, past the marker,
	// the number and two spaces.
	artistsTitleInset = 5
)

// Copy of the lines of the Artists view that hold no row.
const (
	// artistsLoadingArtists follows style.GlyphLoading while the first page of artists loads.
	artistsLoadingArtists = " loading artists"
	// artistsLoadingAlbums follows style.GlyphLoading while the first page of an artist's albums loads.
	artistsLoadingAlbums = " loading albums"
	// artistsUnlistedCopy says the source cannot list its artists.
	artistsUnlistedCopy = "no artist list"
	// artistsEmptyCopy says the source has no artists. No board shows it.
	artistsEmptyCopy = "No artists yet"
)

// column describes one column for drawing, with its lines scrolled to show the cursor. The
// column in focus selects its cursor row, the columns left of it keep theirs as the way to the
// focus, and the columns right of it show none.
//
// Parameters:
//   - pane: the column.
//   - area: the column's cells.
//   - playing: the current item, or the zero item, which marks the playing track.
//
// Returns:
//   - artistsColumn: the column.
func (s *artistsState) column(pane artistsPane, area *layout.Rect, playing *playback.Item) artistsColumn {
	visible := area.Height - table.HeaderRows
	inner, end := area.Col+artistsInset, area.Col+area.Width-artistsInset
	pos := s.position(pane)
	offset := paging.Scrolled(pos.Offset, pos.Cursor, visible, s.count(pane))

	col := artistsColumn{
		title: "", count: "", loading: "", cells: nil, lines: nil, area: *area, first: offset,
		cursor: pos.Cursor - offset, mark: artistsPlain,
	}

	switch {
	case pane == s.focus:
		col.mark = artistsSelected
	case pane < s.focus:
		col.mark = artistsTrail
	default:
		// A column right of the focus shows no cursor.
	}

	switch pane {
	case artistsPaneArtists:
		col.title, col.count, col.loading = tabArtists.title(), countText(s.artists), artistsLoadingArtists
		col.cells = []artistsCell{{col: inner, width: end - inner, kind: artistsCellPrimary, alignRight: false}}
		col.lines = s.artistLines(offset, visible)
	case artistsPaneAlbums:
		year := end - table.YearWidth

		col.title, col.loading = tabAlbums.title(), artistsLoadingAlbums
		col.cells = []artistsCell{
			{col: inner, width: year - table.LengthGap - inner, kind: artistsCellPrimary, alignRight: false},
			{col: year, width: table.YearWidth, kind: artistsCellMuted, alignRight: true},
		}
		col.count, col.lines = s.albumLines(offset, visible)
	default:
		// The numbers are the album detail's, and their column widens for a disc's, such as 2-3,
		// with the title moving right with it.
		numbers := detailNumbers(s.tracks)
		number := artistsNumberWidth

		for _, each := range numbers {
			number = max(number, canvas.Width(each))
		}

		length, title := end-table.LengthWidth, area.Col+artistsTitleInset+number-artistsNumberWidth

		col.title, col.loading = tabTracks.title(), loadingTracksCopy
		col.cells = []artistsCell{
			{col: inner, width: number, kind: artistsCellNumber, alignRight: true},
			{col: title, width: length - table.LengthGap - title, kind: artistsCellPrimary, alignRight: false},
			{col: length, width: table.LengthWidth, kind: artistsCellMuted, alignRight: true},
		}
		col.count, col.lines = s.trackLines(offset, visible, numbers, playing)
	}

	return col
}

// drawArtists draws the Artists panel: the artists of the source, the albums of the artist under
// the artist cursor and the tracks of the album under the album cursor, side by side, and the
// source menu above them while it is open. The column in focus has the accent header and rule
// and the selection on its cursor row. The columns left of it keep their cursor row on the
// alternate surface, and the columns right of it show no cursor. It changes nothing in artists:
// drawing only makes sure each cursor row shows. A click on a row selects it in its column, a
// double-click acts on it as enter does, and a click on the source picker opens the source menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing track.
//   - artists: the Artists view.
//   - menu: the source menu.
//   - marks: which artists, albums and tracks are favorites.
//   - pal: the styles to draw with.
func drawArtists(cv *canvas.Canvas, area *layout.Rect, st *playback.State, artists *artistsState, menu *sourceMenu,
	marks *favoriteMarks, pal *style.Palette,
) {
	spec := artistsPanel(artists, menu, area.Width, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	panes := artistsPanes(&inside)
	divider := pal.Style(theme.Border, theme.Background, false)

	for _, pane := range panes[:artistsColumns-1] {
		for row := pane.Row; row < pane.Row+pane.Height; row++ {
			cv.Text(pane.Col+pane.Width, row, style.EdgeVertical, divider, 1)
		}
	}

	playing, _ := st.NowPlaying()

	for i, pane := range panes {
		which := artistsPaneArtists + artistsPane(i)
		col := artists.column(which, &pane, &playing)
		artists.markLines(which, &col, marks)

		drawArtistsColumn(cv, &col, pal)
		markArtistsColumn(cv, which, &col)
	}

	markSourcePicker(cv, area, &spec)

	if menu.open {
		drawSourceMenu(cv, area, sourcePickerCol(area, &spec), menu, pal)
	}
}

// artistsPanel describes the Artists panel borders: the title with the artist count, and the
// source picker, which a wide panel names. The panel has no toolbar and no position counter.
//
// Parameters:
//   - artists: the Artists view.
//   - menu: the source menu, which colors the picker while it is open.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel's title, count and menus.
func artistsPanel(artists *artistsState, menu *sourceMenu, width int, pal *style.Palette) style.Panel {
	var menus []style.Segment

	if artists.source != "" {
		menus = []style.Segment{sourcePicker(artists.source, menu, pal)}

		if wide(width) {
			label := style.Segment{Style: pal.Style(theme.TextDim, theme.Background, false), Text: sourcePrefix}

			menus = slices.Insert(menus, 0, label)
		}
	}

	return style.Panel{
		Title: tabArtists.title(), Count: countText(artists.artists), Footer: "", Background: theme.Background,
		Toolbar: nil, Menus: menus, CountCells: 0, Dashes: 0, Focused: true,
	}
}

// artistsPanes splits the inside of the Artists panel into its columns, with a divider between
// each two. The columns leave the last inside cell free, as the rule below a table header does,
// and the last inside row free, as the board does.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - [artistsColumns]layout.Rect: the columns, left to right, each from its header down.
func artistsPanes(inside *layout.Rect) [artistsColumns]layout.Rect {
	shares := [artistsColumns]int{artistsArtistsShare, artistsAlbumsShare, artistsTracksShare}
	total := artistsArtistsShare + artistsAlbumsShare + artistsTracksShare
	width := max(inside.Width-1-(artistsColumns-1), 0)

	var panes [artistsColumns]layout.Rect

	col, used := inside.Col, 0

	for i, share := range shares {
		cells := width * share / total
		if i == artistsColumns-1 {
			cells = width - used
		}

		panes[i] = layout.Rect{Col: col, Row: inside.Row, Width: cells, Height: max(inside.Height-1, 0)}

		col, used = col+cells+1, used+cells
	}

	return panes
}
