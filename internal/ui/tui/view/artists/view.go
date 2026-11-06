// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// cellKind is how a value of a row is drawn.
type cellKind int

// highlight is how a row of a column stands out.
type highlight int

// gapKind is why a line of a column holds no row.
type gapKind int

// Favorites reports which of the rows the Artists view shows are favorites.
type Favorites interface {
	// Artist reports whether an artist is a favorite.
	Artist(artist *media.Artist) bool
	// Album reports whether an album is a favorite.
	Album(album *media.Album) bool
	// Track reports whether a track is a favorite.
	Track(track *media.Track) bool
}

// Look is what the Artists panel draws with beside the playback state and its own state: which
// rows are favorites, and the source picker in the top border.
type Look struct {
	// Favorites reports which artists, albums and tracks are favorites.
	Favorites Favorites
	// Menus is the source picker and its label in a wide panel, as the caller draws it in the top
	// border. It is nil before the view lists a source.
	Menus []style.Segment
}

// cellPlace is where one value of a row goes in a column of the Artists view, and how it is
// drawn.
type cellPlace struct {
	// col is the first cell of the value.
	col int
	// width is the most cells the value takes.
	width int
	// kind is how the value is drawn.
	kind cellKind
	// alignRight right-aligns the value within width.
	alignRight bool
}

// columnLine is one line of a column: a loaded row, a row still loading, or a note in place of
// the rows that did not load.
type columnLine struct {
	// cells are the row's values, in the order of the column's cells.
	cells []string
	// gap is the note the line shows in place of a row, or none for a line that holds a row. A
	// line with a note never takes the cursor highlight.
	gap gapKind
	// playing marks the track being heard.
	playing bool
	// pending marks a row that is still loading.
	pending bool
	// favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while
	// it shows no playing marker.
	favorite bool
}

// column is what drawing one column of the Artists view needs.
type column struct {
	// title is the header text.
	title string
	// count follows the header at the right of the column.
	count string
	// loading says what loads while the column's first rows load, such as " loading artists".
	loading string
	// cells place the values of each row.
	cells []cellPlace
	// lines are the visible lines, from the top one down.
	lines []columnLine
	// area holds the column's cells, from its header down to the last row its divider reaches.
	area layout.Rect
	// first is the place in the column's listing of the row the first line shows.
	first int
	// cursor is the position of the cursor row in lines, which may fall outside them.
	cursor int
	// mark is how the cursor row stands out, or the look of a row away from the cursor for no
	// cursor.
	mark highlight
}

// How the values of a row are drawn.
const (
	// cellPrimary is a name or a title.
	cellPrimary cellKind = iota + 1
	// cellNumber is a track number, which takes the playing color with the title.
	cellNumber
	// cellMuted is a year or a length, which is muted as in the Albums and Tracks tables.
	cellMuted
)

// How a row stands out.
const (
	// markPlain is a row away from the cursor. It is also the cursor row of a column right of the
	// focus, which previews the row picked to its left.
	markPlain highlight = iota + 1
	// markTrail is the cursor row of a column left of the focus, the way to the focus.
	markTrail
	// markSelected is the cursor row of the column in focus.
	markSelected
)

// Notes a line shows in place of a row.
const (
	// gapNone is a line that holds a row.
	gapNone gapKind = iota
	// gapLoading says the column's first rows are loading.
	gapLoading
	// gapFailed says the rows from the line on failed to load.
	gapFailed
	// gapUnlisted says the source cannot list its artists.
	gapUnlisted
	// gapEmpty says the source has no artists.
	gapEmpty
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
	// inset is how far a column's text keeps from its left and right edges.
	inset = 1
	// numberWidth is the width of the track number, after the playing marker.
	numberWidth = 2
	// titleInset is where the track title starts in the Tracks column, past the marker,
	// the number and two spaces.
	titleInset = 5
)

// Titles of the Artists view and of its columns, from the 120x36 design board.
const (
	// Title names the Artists view, its panel and its first column.
	Title = "Artists"
	// albumsTitle heads the Albums column.
	albumsTitle = "Albums"
	// tracksTitle heads the Tracks column.
	tracksTitle = "Tracks"
)

// Copy of the lines of the Artists view that hold no row.
const (
	// loadingArtists follows style.GlyphLoading while the first page of artists loads.
	loadingArtists = " loading artists"
	// loadingAlbums follows style.GlyphLoading while the first page of an artist's albums loads.
	loadingAlbums = " loading albums"
	// unlistedCopy says the source cannot list its artists.
	unlistedCopy = "no artist list"
	// emptyCopy says the source has no artists. No board shows it.
	emptyCopy = "No artists yet"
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
//   - column: the column.
func (s *State) columnOf(pane Pane, area *layout.Rect, playing *playback.Item) column {
	visible := area.Height - table.HeaderRows
	inner, end := area.Col+inset, area.Col+area.Width-inset
	pos := s.visible(pane, visible)
	offset := pos.Offset

	col := column{
		title: "", count: "", loading: "", cells: nil, lines: nil, area: *area, first: offset,
		cursor: pos.Cursor - offset, mark: markPlain,
	}

	switch {
	case pane == s.focus:
		col.mark = markSelected
	case pane < s.focus:
		col.mark = markTrail
	default:
		// A column right of the focus shows no cursor.
	}

	switch pane {
	case PaneArtists:
		col.title, col.count, col.loading = Title, s.artists.Count(), loadingArtists
		col.cells = []cellPlace{{col: inner, width: end - inner, kind: cellPrimary, alignRight: false}}
		col.lines = s.artistLines(offset, visible)
	case PaneAlbums:
		year := end - table.YearWidth

		col.title, col.loading = albumsTitle, loadingAlbums
		col.cells = []cellPlace{
			{col: inner, width: year - table.LengthGap - inner, kind: cellPrimary, alignRight: false},
			{col: year, width: table.YearWidth, kind: cellMuted, alignRight: true},
		}
		col.count, col.lines = s.albumLines(offset, visible)
	default:
		// The numbers are the album detail's. Their column widens for a disc's, such as 2-3, and
		// the title moves right with it.
		numbers := caption.TrackNumbers(s.tracks)
		number := numberWidth

		for _, each := range numbers {
			number = max(number, canvas.Width(each))
		}

		length, title := end-table.LengthWidth, area.Col+titleInset+number-numberWidth

		col.title, col.loading = tracksTitle, table.LoadingTracks
		col.cells = []cellPlace{
			{col: inner, width: number, kind: cellNumber, alignRight: true},
			{col: title, width: length - table.LengthGap - title, kind: cellPrimary, alignRight: false},
			{col: length, width: table.LengthWidth, kind: cellMuted, alignRight: true},
		}
		col.count, col.lines = s.trackLines(offset, visible, numbers, playing)
	}

	return col
}

// Draw draws the Artists panel. Side by side, it shows the artists of the source, the albums of
// the artist under the artist cursor and the tracks of the album under the album cursor. The top
// border holds the source picker the caller gives, after an artist's add's progress while one
// runs. The column in focus has the accent header
// and rule and the selection on its cursor row. The columns left of it keep their cursor row on
// the alternate surface, and the columns right of it show no cursor. It changes nothing in
// state: drawing only makes sure each cursor row shows. A click on a row selects it in its
// column, and a double-click acts on it as enter does. The caller marks the source picker and
// draws the source menu over the panel, from the panel Draw returns.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing track.
//   - state: the Artists view.
//   - look: which artists, albums and tracks are favorites, and the source picker.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn, with its title, count and menus.
func Draw(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, look *Look, pal *style.Palette,
) style.Panel {
	spec := panelOf(state, state.addMenus(area, look.Menus, pal))
	inside := style.DrawPanel(cv, area, &spec, pal)
	panes := panesOf(&inside)
	divider := pal.Style(theme.Border, theme.Background, false)

	for _, pane := range panes[:columnCount-1] {
		for row := pane.Row; row < pane.Row+pane.Height; row++ {
			cv.Text(pane.Col+pane.Width, row, style.EdgeVertical, divider, 1)
		}
	}

	playing, _ := st.NowPlaying()

	for i, pane := range panes {
		which := PaneArtists + Pane(i)
		col := state.columnOf(which, &pane, &playing)
		state.markLines(which, &col, look.Favorites)

		drawColumn(cv, &col, pal)
		markColumn(cv, which, &col)
	}

	return spec
}

// panelOf describes the Artists panel borders: the title with the artist count, and the source
// picker the caller gives. The panel has no toolbar and no position counter.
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
		Title: Title, Count: state.artists.Count(), Footer: "", Background: theme.Background,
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
