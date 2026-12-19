// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Column is one column of a table.
type Column struct {
	// Title is the header text.
	Title string
	// Col is the first cell of the column.
	Col int
	// Width is the width of the values.
	Width int
	// AlignRight right-aligns the values within width.
	AlignRight bool
}

// Table is everything Draw needs for one list.
type Table struct {
	// Columns are the columns, left to right.
	Columns []Column
	// Rows are the visible rows, from the top one down.
	Rows []Row
	// MarkerCol is the cell holding the playing marker.
	MarkerCol int
	// Cursor is the position of the highlighted row in rows, which may fall outside them.
	Cursor int
	// Others is the first column drawn in the row's other style, which is the muted one away
	// from the cursor. The columns between the first and it take the secondary style.
	Others int
	// Title is the column of the row's title, which scrolls where it is cut while the row's
	// styles say so. Most tables show the title first, at 0.
	Title int
}

// CursorZone marks where the row under the cursor shows its title. A menu that acts on the row,
// such as the Add to playlist menu, hangs under that mark. A click on the mark does nothing, since
// the row's own zone takes the click. That zone is marked after it.
type CursorZone struct{}

// Table layout inside a panel.
const (
	// HeaderRows is the header and the rule below it.
	HeaderRows = 2
	// MutedFrom is where most tables start their muted columns: after the primary column and
	// one secondary column, as the Albums board shows the album and the artist.
	MutedFrom = 2
)

// Columns more than one table lays out, from the 80x24, 120x36 and 200x50 design boards.
const (
	// AlbumMaxWidth caps the album column of an album table without the genre column, as the
	// 120x36 board does. With the cap, the artist shows next to the album. A table of playlists
	// caps its playlist column the same.
	AlbumMaxWidth = 38
	// ArtistMaxWidth caps the artist column of an album table without the genre column, and the
	// owner column of a table of playlists.
	ArtistMaxWidth = 30
	// YearWidth is the width of the year column.
	YearWidth = 4
	// LengthWidth is the width of the length column.
	LengthWidth = 6
	// LengthTitle heads the length column of every table.
	LengthTitle = "Length"
	// LengthGap is the space between the length and the column before it, such as the year.
	LengthGap = 2
	// StationGap is the space between two columns of a station list, the Radio list's or
	// Browse's.
	StationGap = 2
	// LoadingTracks follows style.GlyphLoading while an album's tracks load, in the album detail
	// and in the Artists view's Tracks column.
	LoadingTracks = " loading tracks"
	// Unavailable reads in the length column in place of the length of a track, a video or a
	// queue entry that its source found cannot play. No board shows it.
	Unavailable = "unavailable"
)

// tagGap is the space between a row's first value and its tag.
const tagGap = 2

// DrawValue draws a value in the column on a row, cut to the column's width and right-aligned
// within it when the column is. A value it cuts can unfold under the pointer.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the row.
//   - text: the value.
//   - paint: the value's style.
func (c Column) DrawValue(cv *canvas.Canvas, row int, text string, paint canvas.Style) {
	start := c.Col
	if c.AlignRight {
		start += max(c.Width-canvas.Width(text), 0)
	}

	cv.FitText(start, row, text, paint, c.Width)
}

// drawTagged draws a value in the column on a row with a tag two cells after it.
//
// Where both do not fit, the value is cut short with an ellipsis and the tag shows in full. A
// column too narrow for the tag draws the value alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the row.
//   - text: the value.
//   - tag: the tag.
//   - paint: the value's style.
//   - tagPaint: the tag's style.
func (c Column) drawTagged(cv *canvas.Canvas, row int, text, tag string, paint, tagPaint canvas.Style) {
	room := c.Width - tagGap - canvas.Width(tag)
	if room <= 0 {
		c.DrawValue(cv, row, text, paint)

		return
	}

	written := cv.FitText(c.Col, row, text, paint, room)
	cv.Text(c.Col+written+tagGap, row, tag, tagPaint, c.Width-written-tagGap)
}

// Draw draws the header, the rule and the visible rows of a table inside an area. A right-aligned
// column's title ends where its values do. The cursor row marks where its title shows, for a menu
// that hangs under it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the inside of the panel.
//   - tbl: the table to draw.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, tbl *Table, pal *style.Palette) {
	header := pal.Style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.Columns {
		start := col.Col
		if col.AlignRight {
			start = col.Col + col.Width - canvas.Width(col.Title)
		}

		cv.Text(start, area.Row, col.Title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, area.Col, area.Row+1, area.Width-1, pal.Style(theme.Border, theme.Background, false))

	visible := area.Height - HeaderRows
	for i := 0; i < visible && i < len(tbl.Rows); i++ {
		row := area.Row + HeaderRows + i
		data := &tbl.Rows[i]

		if len(data.Note) > 0 {
			DrawNote(cv, tbl.Columns[0].Col, row, data.Note)

			continue
		}

		styles := PlainStyles(data, pal)
		if i == tbl.Cursor {
			styles = CursorStyles(pal)
			cv.Fill(area.Col, row, area.Width-1, 1, styles.Secondary)
			MarkCursor(cv, tbl.Columns[0].Col, row)
		}

		if data.Pending && len(data.Cells) == 0 {
			DrawBars(cv, row, tbl.Columns, pal)

			continue
		}

		DrawRow(cv, row, tbl, data, &styles)
	}
}

// Gutter returns the cells beside a table's rows that its rule and its rows leave free: the last
// column of the area, from the first row down. A scrollbar runs there.
//
// Parameters:
//   - area: the area the table takes, its header and rule included.
//
// Returns:
//   - layout.Rect: one column, as tall as the rows that show.
func Gutter(area *layout.Rect) layout.Rect {
	gutter := scrollbar.Column(area)

	gutter.Row, gutter.Height = gutter.Row+HeaderRows, gutter.Height-HeaderRows

	return gutter
}

// MarkRows marks the visible rows of a table that have values, each with the tag of its place in
// the listing. A click on a marked row then selects it. Note rows, such as a loading row, get no
// zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the inside of the panel.
//   - tbl: the table as drawn.
//   - first: the place of the first visible row in the listing.
//   - tag: returns the tag of the row at a place in the listing.
func MarkRows(cv *canvas.Canvas, area *layout.Rect, tbl *Table, first int, tag func(index int) any) {
	visible := area.Height - HeaderRows
	for i := 0; i < visible && i < len(tbl.Rows); i++ {
		if len(tbl.Rows[i].Note) == 0 {
			cv.MarkHover(area.Col, area.Row+HeaderRows+i, area.Width-1, 1, tag(first+i))
		}
	}
}

// Arrowed returns a table's columns with an arrow on the title of the column a list is ordered
// by: up while its lowest value comes first, down while its highest does. The arrow follows a
// title aligned left and comes before one aligned right.
//
// Parameters:
//   - columns: the table's columns, in the order of a row's cells.
//   - at: the place of the column the list is ordered by, or -1 for none.
//   - descending: whether the highest value comes first.
//
// Returns:
//   - []Column: the columns, in a new slice.
//
//nolint:revive // The direction picks the arrow's glyph, not a way through the code.
func Arrowed(columns []Column, at int, descending bool) []Column {
	marked := slices.Clone(columns)
	if at < 0 || at >= len(marked) {
		return marked
	}

	arrow := style.GlyphAscending
	if descending {
		arrow = style.GlyphDescending
	}

	if marked[at].AlignRight {
		marked[at].Title = arrow + marked[at].Title
	} else {
		marked[at].Title += arrow
	}

	return marked
}

// MarkCursor marks where the row under the cursor shows its title with a CursorZone, for a menu
// that hangs under the row.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the title's column.
//   - row: the row's canvas row.
func MarkCursor(cv *canvas.Canvas, col, row int) {
	cv.Mark(col, row, 1, 1, CursorZone{})
}
