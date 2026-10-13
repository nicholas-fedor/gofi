// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	note []segment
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
	// glyphPlaying marks the playing row.
	glyphPlaying = "▶"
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
func drawTable(cv *canvas.Canvas, area *rect, tbl *table, pal *palette) {
	header := pal.style(theme.TextMuted, theme.Background, true)

	for _, col := range tbl.columns {
		start := col.col
		if col.alignRight {
			start = col.col + col.width - canvas.Width(col.title)
		}

		cv.Text(start, area.row, col.title, header, -1)
	}

	// The rule leaves the last inside cell free, as the design does.
	drawRule(cv, area.col, area.row+1, area.width-1, pal.style(theme.Border, theme.Background, false))

	visible := area.height - headerRows
	for i := 0; i < visible && i < len(tbl.rows); i++ {
		row := area.row + headerRows + i
		data := &tbl.rows[i]

		if len(data.note) > 0 {
			drawNote(cv, tbl.columns[0].col, row, data.note)

			continue
		}

		styles := plainStyles(data, pal)
		if i == tbl.cursor {
			styles = cursorStyles(pal)
			cv.Fill(area.col, row, area.width-1, 1, styles.secondary)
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
func markTableRows(cv *canvas.Canvas, area *rect, tbl *table, first int, tag func(index int) any) {
	visible := area.height - headerRows
	for i := 0; i < visible && i < len(tbl.rows); i++ {
		if len(tbl.rows[i].note) == 0 {
			cv.Mark(area.col, area.row+headerRows+i, area.width-1, 1, tag(first+i))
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
func drawNote(cv *canvas.Canvas, col, row int, note []segment) {
	for _, seg := range note {
		col += cv.Text(col, row, seg.text, seg.style, -1)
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
		cv.Text(col, row, glyphPlaying, styles.marker, 1)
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
func plainStyles(data *tableRow, pal *palette) rowStyles {
	primary := pal.style(theme.Text, theme.Background, false)

	switch {
	case data.playing:
		primary = pal.style(theme.Playing, theme.Background, true)
	case data.pending:
		primary = pal.style(theme.TextDim, theme.Background, false)
	default:
		// Other rows keep the body text.
	}

	return rowStyles{
		primary:   primary,
		secondary: pal.style(theme.Text, theme.Background, false),
		other:     pal.style(theme.TextMuted, theme.Background, false),
		marker:    pal.style(theme.Playing, theme.Background, false),
		favorite:  pal.style(theme.Accent, theme.Background, false),
	}
}

// cursorStyles returns the styles of the row under the cursor.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func cursorStyles(pal *palette) rowStyles {
	selected := pal.style(theme.SelectionFg, theme.SelectionBg, false)

	return rowStyles{
		primary:   pal.style(theme.SelectionFg, theme.SelectionBg, true),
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

// scrolled returns the first visible row that keeps cursor in view, with no blank rows below
// the last row while the rows fill the view, so a view that grew shows as many rows as fit.
//
// Parameters:
//   - offset: the current first visible row.
//   - cursor: the highlighted row.
//   - visible: how many rows fit.
//   - count: how many rows there are.
//
// Returns:
//   - int: the new first visible row.
func scrolled(offset, cursor, visible, count int) int {
	switch {
	case visible <= 0:
		return 0
	case cursor < offset:
		offset = cursor
	case cursor >= offset+visible:
		offset = cursor - visible + 1
	default:
		// The cursor is in view.
	}

	return max(min(offset, count-visible), 0)
}

// cardRows returns how many rows of a grid count cards fill, cols to a row.
//
// Parameters:
//   - count: how many cards there are, up to [math.MaxInt] for no bound.
//   - cols: how many cards a row holds.
//
// Returns:
//   - int: the rows, the last one perhaps part full.
func cardRows(count, cols int) int {
	if count <= 0 || cols <= 0 {
		return 0
	}

	// Counting from the last card cannot overflow, even for no bound.
	return (count-1)/cols + 1
}
