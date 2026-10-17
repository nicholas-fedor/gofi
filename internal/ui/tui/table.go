// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// column is one column of a table.
type column struct {
	// title is the header text.
	title string
	// col is the first cell of the column.
	col int
	// width is the width of the values.
	width int
	// alignRight right-aligns the values within width.
	alignRight bool
}

// tableRow is one row of a table.
type tableRow struct {
	// cells are the values, one per column. The first is the primary column.
	cells []string
	// note is a message drawn from the first column in place of the cells, such as a loading or
	// an error row. A row with a note never takes the cursor highlight.
	note []style.Segment
	// playing marks the row that holds what is being heard.
	playing bool
	// pending marks a row that is still loading, whose cells are drawn dim.
	pending bool
	// favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while
	// it shows no playing marker.
	favorite bool
}

// rowStyles are the styles of one table row.
type rowStyles struct {
	// primary styles the first column.
	primary canvas.Style
	// secondary styles the columns after the first, up to the table's others.
	secondary canvas.Style
	// other styles the columns from the table's others on.
	other canvas.Style
	// marker styles the playing marker.
	marker canvas.Style
	// favorite styles the favorite's mark.
	favorite canvas.Style
}

// table is everything drawTable needs for one list.
type table struct {
	// columns are the columns, left to right.
	columns []column
	// rows are the visible rows, from the top one down.
	rows []tableRow
	// markerCol is the cell holding the playing marker.
	markerCol int
	// cursor is the position of the highlighted row in rows, which may fall outside them.
	cursor int
	// others is the first column drawn in the row's other style, which is the muted one away
	// from the cursor. The columns between the first and it take the secondary style.
	others int
}

// Table layout inside a panel.
const (
	// headerRows is the header and the rule below it.
	headerRows = 2
	// mutedFrom is where most tables start their muted columns: after the primary column and
	// one secondary column, as the Albums board shows the album and the artist.
	mutedFrom = 2
)

// drawTable draws the header, the rule and the visible rows of tbl inside area. A right-aligned
// column's title ends where its values do. The cursor row marks where its title shows, for a
// menu that hangs under it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the inside of the panel.
//   - tbl: the table to draw.
//   - pal: the styles to draw with.
func drawTable(cv *canvas.Canvas, area *layout.Rect, tbl *table, pal *style.Palette) {
	header := pal.Style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.columns {
		start := col.col
		if col.alignRight {
			start = col.col + col.width - canvas.Width(col.title)
		}

		cv.Text(start, area.Row, col.title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	style.DrawRule(cv, area.Col, area.Row+1, area.Width-1, pal.Style(theme.Border, theme.Background, false))

	visible := area.Height - headerRows
	for i := 0; i < visible && i < len(tbl.rows); i++ {
		row := area.Row + headerRows + i
		data := &tbl.rows[i]

		if len(data.note) > 0 {
			drawNote(cv, tbl.columns[0].col, row, data.note)

			continue
		}

		styles := plainStyles(data, pal)
		if i == tbl.cursor {
			styles = cursorStyles(pal)
			cv.Fill(area.Col, row, area.Width-1, 1, styles.secondary)
			markCursor(cv, tbl.columns[0].col, row)
		}

		drawTableRow(cv, row, tbl, data, &styles)
	}
}

// markTableRows marks the visible rows of tbl that hold a value, each with the tag of its place
// in the listing, so a click on a row selects it. Note rows, such as a loading row, get no zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the inside of the panel.
//   - tbl: the table as drawn.
//   - first: the place of the first visible row in the listing.
//   - tag: returns the tag of the row at a place in the listing.
func markTableRows(cv *canvas.Canvas, area *layout.Rect, tbl *table, first int, tag func(index int) any) {
	visible := area.Height - headerRows
	for i := 0; i < visible && i < len(tbl.rows); i++ {
		if len(tbl.rows[i].note) == 0 {
			cv.Mark(area.Col, area.Row+headerRows+i, area.Width-1, 1, tag(first+i))
		}
	}
}

// drawNote draws the segments of a note row one after another.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first cell of the note.
//   - row: the canvas row to draw on.
//   - note: the segments of the note.
func drawNote(cv *canvas.Canvas, col, row int, note []style.Segment) {
	for _, seg := range note {
		col += cv.Text(col, row, seg.Text, seg.Style, -1)
	}
}

// drawTableRow draws one row with styles.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - tbl: the table the row belongs to.
//   - data: the row.
//   - styles: the styles of the row.
func drawTableRow(cv *canvas.Canvas, row int, tbl *table, data *tableRow, styles *rowStyles) {
	drawMarker(cv, tbl.markerCol, row, data, styles)

	for i, col := range tbl.columns {
		if i >= len(data.cells) {
			break
		}

		text := canvas.Fit(data.cells[i], col.width)

		start := col.col
		if col.alignRight {
			start = col.col + col.width - canvas.Width(text)
		}

		cv.Text(start, row, text, styles.cell(i, tbl.others), col.width)
	}
}

// drawMarker draws a row's marker cell: the playing marker on the row that holds what is being
// heard, or else the favorite's mark on a favorite.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the marker cell's column.
//   - row: the canvas row to draw on.
//   - data: the row.
//   - styles: the styles of the row.
func drawMarker(cv *canvas.Canvas, col, row int, data *tableRow, styles *rowStyles) {
	switch {
	case data.playing:
		cv.Text(col, row, style.GlyphPlaying, styles.marker, 1)
	case data.favorite:
		cv.Text(col, row, glyphFavorite, styles.favorite, 1)
	default:
		// The marker cell stays blank.
	}
}

// plainStyles returns the styles of a row away from the cursor.
//
// Parameters:
//   - data: the row, whose playing flag brightens the primary column and whose pending flag
//     dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func plainStyles(data *tableRow, pal *style.Palette) rowStyles {
	primary := pal.Style(theme.Text, theme.Background, false)

	switch {
	case data.playing:
		primary = pal.Style(theme.Playing, theme.Background, true)
	case data.pending:
		primary = pal.Style(theme.TextDim, theme.Background, false)
	default:
		// Other rows keep the body text.
	}

	return rowStyles{
		primary:   primary,
		secondary: pal.Style(theme.Text, theme.Background, false),
		other:     pal.Style(theme.TextMuted, theme.Background, false),
		marker:    pal.Style(theme.Playing, theme.Background, false),
		favorite:  pal.Style(theme.Accent, theme.Background, false),
	}
}

// cursorStyles returns the styles of the row under the cursor.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func cursorStyles(pal *style.Palette) rowStyles {
	selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	return rowStyles{
		primary:   pal.Style(theme.SelectionFg, theme.SelectionBg, true),
		secondary: selected,
		other:     selected,
		marker:    selected,
		favorite:  selected,
	}
}

// cell returns the style of column i.
//
// Parameters:
//   - i: the column index.
//   - others: the first column in the other style.
//
// Returns:
//   - canvas.Style: the primary style for the first column, the secondary style up to others,
//     and the other style from others on.
func (r *rowStyles) cell(i, others int) canvas.Style {
	switch {
	case i == 0:
		return r.primary
	case i < others:
		return r.secondary
	default:
		return r.other
	}
}
