// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// queueColumns are the columns of the Queue list inside a panel.
type queueColumns struct {
	// marker is the cell of the playing marker.
	marker int
	// indexEnd is the column just right of the entry numbers.
	indexEnd int
	// title is the first column of the titles.
	title int
	// titleWidth is the width of the titles.
	titleWidth int
	// artist is the first column of the artists.
	artist int
	// artistWidth is the width of the artists.
	artistWidth int
	// album is the first column of the albums.
	album int
	// albumWidth is the width of the albums.
	albumWidth int
	// lengthEnd is the column just right of the lengths.
	lengthEnd int
}

// Queue panel layout and copy, from the design board.
const (
	// queuePanelTitle is the panel name.
	queuePanelTitle = "Queue"
	// queueIndexDigits is the fewest cells the entry numbers take, so short queues line up with
	// the board.
	queueIndexDigits = 3
	// queueMarkerCells is the cell left of the entry numbers that holds the playing marker.
	queueMarkerCells = 1
	// queueTitleShare and queueTitleParts give the title two fifths of the room between the
	// title column and the length. The artist and the album split the rest.
	queueTitleShare = 2
	// queueTitleParts is the denominator of the title's share.
	queueTitleParts = 5
	// queueToolbarInset is how far the toolbar ends from the right edge: the corner, five rule
	// cells and a space, as the board places it.
	queueToolbarInset = 7
	// queueToolbarDashes is the shortest rule kept between the title and the toolbar.
	queueToolbarDashes = 2
)

// drawQueue draws the Queue panel: the track count and total time in the top border with the
// toolbar, the played and up next counts in the bottom border, and the visible entries with the
// cursor row highlighted and the favorites marked. It changes nothing in state: the cursor and
// scroll position change only in the update loop, and drawing only makes sure the cursor row
// shows. A click on a row selects it, a double-click plays it, and a click on a toolbar button
// does what its key does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state whose queue shows.
//   - state: the cursor and scroll position.
//   - marks: which entries are favorites.
//   - pal: the styles to draw with.
func drawQueue(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *queueState, marks *favoriteMarks,
	pal *style.Palette,
) {
	count := queueCount(st.Queue)

	inside := style.DrawPanel(cv, area, &style.Panel{
		Title:      queuePanelTitle,
		Count:      count,
		Footer:     queueFooter(len(st.Queue), st.Index()),
		Toolbar:    nil,
		Menus:      nil,
		Background: theme.Background,
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}, pal)

	titleEnd := area.Col + layout.Margin + canvas.Width(" "+queuePanelTitle) + 1
	if count != "" {
		titleEnd += canvas.Width(" " + count)
	}

	toolbar := queueToolbar(st, pal)
	markQueueToolbar(cv, area.Row, drawQueueToolbar(cv, area, titleEnd, toolbar, pal), toolbar)
	drawQueueList(cv, &inside, st, state, marks, pal)
}

// queueLayout returns the columns of the Queue list inside a panel. The playing marker takes
// the first cell, and the entry numbers end three cells later, or further for a queue of a
// thousand entries or more. The title follows after a gap, and the length ends one cell before
// the border, as the rule below the header does. The title takes two fifths of the room
// between them, and the artist and the album split the rest, which lands every column where the
// 120-column board has it.
//
// Parameters:
//   - inside: the inside of the panel.
//   - count: how many entries the queue holds.
//
// Returns:
//   - queueColumns: the columns.
func queueLayout(inside *layout.Rect, count int) queueColumns {
	indexEnd := inside.Col + queueMarkerCells + max(len(strconv.Itoa(count)), queueIndexDigits)
	title := indexEnd + layout.Margin
	lengthEnd := inside.Col + inside.Width - 1

	room := max(lengthEnd-table.LengthWidth-title, 0)
	titleRoom := room * queueTitleShare / queueTitleParts
	artistRoom := (room - titleRoom) / layout.Halves
	albumRoom := room - titleRoom - artistRoom

	return queueColumns{
		marker:      inside.Col,
		indexEnd:    indexEnd,
		title:       title,
		titleWidth:  max(titleRoom-layout.Margin, 0),
		artist:      title + titleRoom,
		artistWidth: max(artistRoom-layout.Margin, 0),
		album:       title + titleRoom + artistRoom,
		albumWidth:  max(albumRoom-layout.Margin, 0),
		lengthEnd:   lengthEnd,
	}
}

// queueToolbar returns the buttons of the Queue toolbar: shuffle, the repeat mode and clear,
// joined by rule cells.
//
// Parameters:
//   - st: the playback state, whose repeat mode the repeat button names.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the buttons and the rules between them.
func queueToolbar(st *playback.State, pal *style.Palette) []style.Segment {
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)
	rule := pal.Style(theme.BorderFocus, theme.Background, false)

	return []style.Segment{
		{Style: button, Text: " " + style.GlyphShuffle + " Shuffle "},
		{Style: rule, Text: style.GlyphRule},
		{Style: button, Text: " " + style.GlyphRepeat + " Repeat " + st.Repeat.String() + " "},
		{Style: rule, Text: style.GlyphRule},
		{Style: button, Text: " Clear "},
	}
}

// drawQueueToolbar draws the toolbar into the top border, ending queueToolbarInset cells from
// the right edge with a space either side. A panel too narrow to keep a short rule between the
// title and the toolbar shows no toolbar.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - titleEnd: the column just right of the title, its count and the space after them.
//   - toolbar: the buttons and the rules between them.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the column of the toolbar's first button, or -1 when the toolbar does not show.
func drawQueueToolbar(
	cv *canvas.Canvas, area *layout.Rect, titleEnd int, toolbar []style.Segment, pal *style.Palette,
) int {
	start := area.Col + area.Width - queueToolbarInset - style.MenusWidth(toolbar)
	if start-1-titleEnd < queueToolbarDashes {
		return -1
	}

	cv.Text(start-1, area.Row, " ", pal.Base, 1)

	col := start
	for _, seg := range toolbar {
		col += cv.Text(col, area.Row, seg.Text, seg.Style, -1)
	}

	cv.Text(col, area.Row, " ", pal.Base, 1)

	return start
}

// markQueueToolbar marks the buttons of the Queue toolbar: shuffle, which shuffles the entries up
// next, the repeat mode, which changes it, and clear, as their keys do.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the toolbar's row.
//   - col: the column of the first button, or -1 when the toolbar does not show.
//   - toolbar: the buttons and the rules between them, as queueToolbar returns them.
func markQueueToolbar(cv *canvas.Canvas, row, col int, toolbar []style.Segment) {
	if col < 0 {
		return
	}

	tags := []any{
		queueToolZone{key: queueShuffleKey},
		nil,
		transportZone{key: keymap.Repeat},
		nil,
		queueToolZone{key: queueClearKey},
	}

	for i, seg := range toolbar {
		width := canvas.Width(seg.Text)

		if i < len(tags) && tags[i] != nil {
			cv.Mark(col, row, width, 1, tags[i])
		}

		col += width
	}
}

// drawQueueHeader draws the column titles and the rule below them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - cols: the columns of the list.
//   - pal: the styles to draw with.
func drawQueueHeader(cv *canvas.Canvas, inside *layout.Rect, cols *queueColumns, pal *style.Palette) {
	row, header := inside.Row, pal.MutedBold

	cv.Text(cols.indexEnd-1, row, "#", header, 1)
	cv.Text(cols.title, row, "Title", header, cols.titleWidth)
	cv.Text(cols.artist, row, "Artist", header, cols.artistWidth)
	cv.Text(cols.album, row, "Album", header, cols.albumWidth)
	cv.Text(cols.lengthEnd-table.LengthWidth, row, table.LengthTitle, header, table.LengthWidth)

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, inside.Col, row+1, inside.Width-1, pal.Border)
}

// drawQueueList draws the header and the visible entries below it, with the cursor row
// highlighted, the playing entry marked, and the favorites marked where no playing marker shows.
// An entry its source found cannot play is dim, with unavailable in place of its length. The
// cursor row marks where its title shows, for the Add to playlist menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - st: the playback state whose queue shows.
//   - state: the cursor and scroll position.
//   - marks: which entries are favorites.
//   - pal: the styles to draw with.
func drawQueueList(
	cv *canvas.Canvas, inside *layout.Rect, st *playback.State, state *queueState, marks *favoriteMarks,
	pal *style.Palette,
) {
	entries, playing := st.Queue, st.Index()
	cols := queueLayout(inside, len(entries))
	visible := inside.Height - table.HeaderRows
	cursor := state.position(st)
	first := state.top(st, visible)

	drawQueueHeader(cv, inside, &cols, pal)

	for at := first; at < first+visible && at < len(entries); at++ {
		row, item := inside.Row+table.HeaderRows+at-first, &entries[at].Item
		length := queueLength(item)

		styles := queueRowStyles(queueRoleOf(at, playing), pal)
		if state.unavailable(item) {
			styles, length = queueGoneStyles(pal), unavailableCopy
		}

		if at == cursor {
			styles = queueCursorStyles(pal)
			cv.Fill(inside.Col, row, inside.Width-1, 1, styles.other)
			table.MarkCursor(cv, cols.title, row)
		}

		switch {
		case at == playing:
			cv.Text(cols.marker, row, style.GlyphPlaying, styles.marker, 1)
		case queueFavorite(item, marks):
			cv.Text(cols.marker, row, style.GlyphFavorite, styles.favorite, 1)
		default:
			// The marker cell stays blank.
		}

		cols.drawEntry(cv, row, at, item, length, &styles)
		cv.Mark(inside.Col, row, inside.Width-1, 1, queueRowZone{index: at})
	}
}

// top returns the first entry the list shows: the one that keeps the cursor in view, with no
// blank rows below the last entry.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - visible: how many entries the list shows.
//
// Returns:
//   - int: the position of the first visible entry.
func (s *queueState) top(st *playback.State, visible int) int {
	return paging.Scrolled(s.offset, s.position(st), visible, len(st.Queue))
}

// point puts the cursor on an entry a click picked, keeping the entries that show where they
// are.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the entry's position in play order.
func (s *queueState) point(st *playback.State, at int) {
	s.offset = s.top(st, s.rows)
	s.place(st, at)
}

// drawEntry draws the number, title, artist, album and length of one entry in the columns. A
// length wider than the column, such as unavailable, cuts the album short of it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - at: the entry's position in play order, from zero.
//   - item: the entry's item.
//   - length: what the length column reads, such as 6:05.
//   - styles: the styles of the row.
func (c *queueColumns) drawEntry(
	cv *canvas.Canvas, row, at int, item *playback.Item, length string, styles *queueStyles,
) {
	num := strconv.Itoa(at + 1)
	albumWidth := max(min(c.albumWidth, c.lengthEnd-canvas.Width(length)-layout.Margin-c.album), 0)

	cv.Text(c.indexEnd-canvas.Width(num), row, num, styles.index, -1)
	cv.Text(c.title, row, canvas.Fit(item.Title, c.titleWidth), styles.title, -1)
	cv.Text(c.artist, row, canvas.Fit(item.Artist, c.artistWidth), styles.other, -1)
	cv.Text(c.album, row, canvas.Fit(item.Album, albumWidth), styles.other, -1)
	cv.Text(c.lengthEnd-canvas.Width(length), row, length, styles.length, -1)
}
