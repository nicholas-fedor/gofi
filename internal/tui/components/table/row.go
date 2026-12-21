// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Row is one row of a table.
type Row struct {
	// Cells are the values, one per column, the first of which is the primary column.
	Cells []string
	// Tag follows the first cell's value two cells on, in its own style, such as the read-only mark
	// of a playlist, or is "" for none. Where both do not fit, the value is cut short and the tag
	// shows in full.
	Tag string
	// Note is a message drawn from the first column in place of the cells, such as a loading or an
	// error row. A row with a note never takes the cursor highlight.
	Note []style.Segment
	// Playing marks the row of what is being heard.
	Playing bool
	// Pending marks a row that is still loading. One without cells shows bars where its values will
	// show, and one with cells, such as a row that creates something, draws them dim.
	Pending bool
	// Favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while it
	// shows no playing marker and no failed marker.
	Favorite bool
	// Failed marks a row whose item would not play, such as a station whose stream failed. Its
	// marker cell shows the failed mark while it shows no playing marker.
	Failed bool
	// Selected marks a row the user picked. Its marker cell shows the selection mark while it shows
	// no playing marker and no failed marker, and away from the cursor its cells take the accent.
	Selected bool
}

// FailedCopy follows [style.GlyphFailed] in the row shown where a page of a listing failed to
// load.
const FailedCopy = " load failed"

// DrawNote draws the segments of a note row one after another.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first cell of the note.
//   - row: the canvas row to draw on.
//   - note: the segments of the note.
func DrawNote(cv *canvas.Canvas, col, row int, note []style.Segment) {
	for _, seg := range note {
		col += cv.Text(col, row, seg.Text, seg.Style, -1)
	}
}

// DrawRow draws one row with styles. The title scrolls where it is cut while the styles say so.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row to draw on.
//   - tbl: the table the row belongs to.
//   - data: the row.
//   - styles: the styles of the row.
func DrawRow(cv *canvas.Canvas, row int, tbl *Table, data *Row, styles *Styles) {
	DrawMarker(cv, tbl.MarkerCol, row, data, styles)

	for i, col := range tbl.Columns {
		if i >= len(data.Cells) {
			break
		}

		if i == 0 && data.Tag != "" {
			col.drawTagged(cv, row, data.Cells[i], data.Tag, styles.cell(i, tbl.Others), styles.Tag)

			continue
		}

		// A title at rest is cut and unfolds under the pointer, where this draws it whole.
		value := data.Cells[i]
		if i == tbl.Title && styles.Scrolls {
			if shown := cv.Scrolled(value, col.Width); shown != canvas.Fit(value, col.Width) {
				value = shown
			}
		}

		col.DrawValue(cv, row, value, styles.cell(i, tbl.Others))
	}
}

// DrawMarker draws a row's marker cell:
//   - the playing marker on the row of what is being heard.
//   - else the failed mark on a row that would not play.
//   - else the selection mark on a row the user picked.
//   - else the favorite's mark on a favorite.
//
// A list that draws its own cells, such as a station list, draws its marker through it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the marker cell's column.
//   - row: the canvas row to draw on.
//   - data: the row.
//   - styles: the styles of the row.
func DrawMarker(cv *canvas.Canvas, col, row int, data *Row, styles *Styles) {
	switch {
	case data.Playing:
		cv.Text(col, row, style.GlyphPlaying, styles.Marker, 1)
	case data.Failed:
		cv.Text(col, row, style.GlyphFailed, styles.Failed, 1)
	case data.Selected:
		cv.Text(col, row, style.GlyphSelected, styles.Selected, 1)
	case data.Favorite:
		cv.Text(col, row, style.GlyphFavorite, styles.Favorite, 1)
	default:
		// The marker cell is left blank.
	}
}

// EmptyRow returns the one row of a list that holds nothing, its note in text-dim.
//
// Parameters:
//   - note: the note, such as No albums yet.
//   - pal: the styles to draw with.
//
// Returns:
//   - Row: the row.
func EmptyRow(note string, pal *style.Palette) Row {
	return Row{
		Cells: nil, Note: []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: note}},
		Tag: "", Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
	}
}

// FailedRow returns the row shown where a page of a listing failed to load.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - Row: the row, which shows the key that loads the listing again.
func FailedRow(pal *style.Palette) Row {
	return Row{Cells: nil, Tag: "", Note: []style.Segment{
		{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + FailedCopy},
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: keymap.Refresh},
	}, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false}
}
