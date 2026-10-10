// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	area rect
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
	// artistsLoadingArtists follows glyphLoading while the first page of artists loads.
	artistsLoadingArtists = " loading artists"
	// artistsLoadingAlbums follows glyphLoading while the first page of an artist's albums loads.
	artistsLoadingAlbums = " loading albums"
	// artistsUnlistedCopy says the source cannot list its artists.
	artistsUnlistedCopy = "no artist list"
)

// albumLines returns the count and the visible lines of the Albums column: nothing until an
// artist is picked, and then the picked artist's albums as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - string: the count of the artist's albums, or "".
//   - []artistsLine: the lines.
func (s *artistsState) albumLines(first, visible int) (string, []artistsLine) {
	if s.artist.ref == "" {
		return "", nil
	}

	return countText(s.albums), artistsWindowLines(s.albums, first, visible, func(album *sources.Album) artistsLine {
		cells := []string{album.Title, yearText(album.Year)}

		return artistsLine{cells: cells, gap: artistsNoGap, playing: false, pending: false}
	})
}

// artistLines returns the visible lines of the Artists column: a note when the source cannot
// list its artists, and otherwise the artists as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - []artistsLine: the lines.
func (s *artistsState) artistLines(first, visible int) []artistsLine {
	switch {
	case s.unlisted():
		return []artistsLine{artistsGapLine(artistsGapUnlisted)}
	case s.gen == 0:
		return nil
	default:
		return artistsWindowLines(s.artists, first, visible, func(artist *sources.Artist) artistsLine {
			return artistsLine{cells: []string{artist.Name}, gap: artistsNoGap, playing: false, pending: false}
		})
	}
}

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
func (s *artistsState) column(pane artistsPane, area *rect, playing *playback.Item) artistsColumn {
	visible := area.height - headerRows
	inner, end := area.col+artistsInset, area.col+area.width-artistsInset
	pos := s.position(pane)
	offset := scrolled(pos.offset, pos.cursor, visible)

	col := artistsColumn{
		title: "", count: "", loading: "", cells: nil, lines: nil, area: *area, first: offset,
		cursor: pos.cursor - offset, mark: artistsPlain,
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
		year := end - yearWidth

		col.title, col.loading = tabAlbums.title(), artistsLoadingAlbums
		col.cells = []artistsCell{
			{col: inner, width: year - lengthGap - inner, kind: artistsCellPrimary, alignRight: false},
			{col: year, width: yearWidth, kind: artistsCellMuted, alignRight: true},
		}
		col.count, col.lines = s.albumLines(offset, visible)
	default:
		length, title := end-lengthWidth, area.col+artistsTitleInset

		col.title, col.loading = tabTracks.title(), loadingTracksCopy
		col.cells = []artistsCell{
			{col: inner, width: artistsNumberWidth, kind: artistsCellNumber, alignRight: true},
			{col: title, width: length - lengthGap - title, kind: artistsCellPrimary, alignRight: false},
			{col: length, width: lengthWidth, kind: artistsCellMuted, alignRight: true},
		}
		col.count, col.lines = s.trackLines(offset, visible, playing)
	}

	return col
}

// trackLines returns the count and the visible lines of the Tracks column: nothing until an
// album is picked, a note while its tracks load or when they failed to, and then its tracks.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - playing: the current item, or the zero item, which marks the playing track.
//
// Returns:
//   - string: the count of the album's tracks, or "".
//   - []artistsLine: the lines.
func (s *artistsState) trackLines(first, visible int, playing *playback.Item) (string, []artistsLine) {
	switch {
	case s.album.ref == "":
		return "", nil
	case !s.tracksDone:
		return "", []artistsLine{artistsGapLine(artistsGapLoading)}
	case s.tracksErr != nil:
		return "", []artistsLine{artistsGapLine(artistsGapFailed)}
	default:
		// The tracks have loaded.
	}

	lines := make([]artistsLine, 0, max(min(visible, len(s.tracks)-first), 0))

	for i := first; i < first+visible && i < len(s.tracks); i++ {
		lines = append(lines, artistsTrackLine(&s.tracks[i], playing))
	}

	return thousands(len(s.tracks)), lines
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
//   - pal: the styles to draw with.
func drawArtists(cv *canvas.Canvas, area *rect, st *playback.State, artists *artistsState, menu *sourceMenu,
	pal *palette,
) {
	spec := artistsPanel(artists, menu, area.width, pal)
	inside := drawPanel(cv, area, &spec, pal)
	panes := artistsPanes(&inside)
	divider := pal.style(theme.Border, theme.Background, false)

	for _, pane := range panes[:artistsColumns-1] {
		for row := pane.row; row < pane.row+pane.height; row++ {
			cv.Text(pane.col+pane.width, row, edgeVertical, divider, 1)
		}
	}

	playing, _ := current(st)

	for i, pane := range panes {
		which := artistsPaneArtists + artistsPane(i)
		col := artists.column(which, &pane, &playing)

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
//   - panelSpec: the panel's title, count and menus.
func artistsPanel(artists *artistsState, menu *sourceMenu, width int, pal *palette) panelSpec {
	var menus []segment

	if artists.source != "" {
		menus = []segment{sourcePicker(artists.source, menu, pal)}

		if wide(width) {
			label := segment{style: pal.style(theme.TextDim, theme.Background, false), text: sourcePrefix}

			menus = slices.Insert(menus, 0, label)
		}
	}

	return panelSpec{
		title: tabArtists.title(), count: countText(artists.artists), footer: "", background: theme.Background,
		toolbar: nil, menus: menus, countCells: 0, dashes: 0, focused: true,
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
//   - [artistsColumns]rect: the columns, left to right, each from its header down.
func artistsPanes(inside *rect) [artistsColumns]rect {
	shares := [artistsColumns]int{artistsArtistsShare, artistsAlbumsShare, artistsTracksShare}
	total := artistsArtistsShare + artistsAlbumsShare + artistsTracksShare
	width := max(inside.width-1-(artistsColumns-1), 0)

	var panes [artistsColumns]rect

	col, used := inside.col, 0

	for i, share := range shares {
		cells := width * share / total
		if i == artistsColumns-1 {
			cells = width - used
		}

		panes[i] = rect{col: col, row: inside.row, width: cells, height: max(inside.height-1, 0)}

		col, used = col+cells+1, used+cells
	}

	return panes
}
