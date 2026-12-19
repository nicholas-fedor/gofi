// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package column

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// drawLine draws one line of a column: its note, or its values with the cursor highlight on the
// cursor row and the playing marker before a playing track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - i: the position of the line in the column's lines.
//   - pal: the styles to draw with.
func drawLine(cv *canvas.Canvas, col *Column, i int, pal *style.Palette) {
	area := &col.Area
	row := area.Row + table.HeaderRows + i
	line := &col.Lines[i]

	if drawRowless(cv, col, line, row, pal) {
		return
	}

	mark := MarkPlain
	if i == col.Cursor {
		mark = col.Mark
	}

	if mark != MarkPlain {
		cv.Fill(area.Col, row, area.Width-1, 1, cellStyle(CellPrimary, line, mark, pal))
	}

	if mark == MarkSelected {
		table.MarkCursor(cv, primaryCol(col), row)
	}

	switch {
	case line.Playing:
		cv.Text(area.Col, row, style.GlyphPlaying, cellStyle(CellNumber, line, mark, pal), 1)
	case line.Favorite:
		cv.Text(area.Col, row, style.GlyphFavorite, markStyle(mark, pal), 1)
	default:
		// The marker cell is left blank.
	}

	for j, cell := range col.Cells[:min(len(col.Cells), len(line.Cells))] {
		text := canvas.Fit(line.Cells[j], cell.Width)

		start := cell.Col
		if cell.AlignRight {
			start += cell.Width - canvas.Width(text)
		}

		cv.Text(start, row, text, cellStyle(cell.Kind, line, mark, pal), cell.Width)
	}
}

// primaryCol returns the first column of a column's name or title, where a menu that acts on its
// cursor row hangs from.
//
// Parameters:
//   - col: the column.
//
// Returns:
//   - int: the column of its primary cell, or of the column's inside when it has none.
func primaryCol(col *Column) int {
	for _, cell := range col.Cells {
		if cell.Kind == CellPrimary {
			return cell.Col
		}
	}

	return col.Area.Col + Inset
}

// markStyle returns the style of a favorite's mark: the accent on the line's background, or the
// selection's text on the cursor row of the column in focus.
//
// Parameters:
//   - mark: how the line stands out.
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: the style.
func markStyle(mark highlight, pal *style.Palette) canvas.Style {
	switch mark {
	case MarkSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, false)
	case MarkTrail:
		return pal.Style(theme.Accent, theme.SurfaceAlt, false)
	default:
		return pal.Style(theme.Accent, theme.Background, false)
	}
}

// drawNote draws the segments of a note one after another, cut to width cells.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first cell of the note.
//   - row: the canvas row to draw on.
//   - width: the most cells the note takes.
//   - note: the segments of the note.
func drawNote(cv *canvas.Canvas, col, row, width int, note []style.Segment) {
	for _, seg := range note {
		if width <= 0 {
			return
		}

		used := cv.Text(col, row, canvas.Fit(seg.Text, width), seg.Style, width)

		col, width = col+used, width-used
	}
}

// noteOf returns the note a line shows in place of a row. The loading note is the glyph and what
// loads, as the Albums tab's is. The failure note shows the key that loads the source again. The
// notes for a source that cannot list its artists and for one that has none are dim, as a source
// out of search is in the Search view.
//
// Parameters:
//   - gap: the note.
//   - loading: what loads in the line's column, such as " loading artists".
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a line that shows a row.
func noteOf(gap gapKind, loading string, pal *style.Palette) []style.Segment {
	switch gap {
	case GapLoading:
		return []style.Segment{
			{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: loading + style.GlyphPending},
		}
	case GapFailed:
		return []style.Segment{
			{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + table.FailedCopy},
			{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: keymap.Refresh},
		}
	case GapUnlisted:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: unlistedCopy}}
	case GapEmpty:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: emptyCopy}}
	default:
		return nil
	}
}

// cellStyle returns the style of a value of a line. The cursor row of the column in focus takes
// the selection, with its name or title bold. The cursor row of a column left of the focus keeps
// its colors on the alternate surface, with its name bold. A playing track takes the playing
// color in its marker, number and title, with the title bold. A row still loading is dim. Years
// and lengths are muted away from the selection. The playing title and the muted years and
// lengths match the Albums, Tracks, Queue and album detail boards, where the Artists board draws
// a regular title and dim years and lengths.
//
// Parameters:
//   - kind: how the value is drawn.
//   - line: the line.
//   - mark: how the line stands out.
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: the style.
func cellStyle(kind cellKind, line *Line, mark highlight, pal *style.Palette) canvas.Style {
	primary := kind == CellPrimary
	background, text := theme.Background, theme.Text

	switch mark {
	case MarkSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, primary)
	case MarkTrail:
		background = theme.SurfaceAlt
	default:
		// Other rows keep the panel background.
	}

	switch {
	case kind == CellMuted:
		text = theme.TextMuted
	case line.Playing:
		text = theme.Playing
	case line.Pending:
		text = theme.TextDim
	default:
		// Names, titles and numbers keep the body text.
	}

	return pal.Style(text, background, primary && (mark == MarkTrail || line.Playing))
}

// drawRowless draws a line that shows no row: the note in place of rows that did not load, or the
// bars of a row still loading.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - line: the line.
//   - row: the canvas row.
//   - pal: the styles to draw with.
//
// Returns:
//   - bool: whether the line shows no row, which it then drew.
func drawRowless(cv *canvas.Canvas, col *Column, line *Line, row int, pal *style.Palette) bool {
	area := &col.Area

	switch {
	case line.Gap != GapNone:
		note := noteOf(line.Gap, col.Loading, pal)
		drawNote(cv, area.Col+Inset, row, area.Width-Inset*style.BorderCells, note)

		return true
	case line.Pending && len(line.Cells) == 0:
		table.DrawBars(cv, row, barColumns(col.Cells), pal)

		return true
	default:
		return false
	}
}

// barColumns returns the places of a column's cells as table columns, for the bars of a row that
// loads.
//
// Parameters:
//   - places: the places of the column's cells.
//
// Returns:
//   - []table.Column: the columns, left to right.
func barColumns(places []CellPlace) []table.Column {
	columns := make([]table.Column, 0, len(places))
	for _, place := range places {
		columns = append(columns, table.Column{
			Title: "", Col: place.Col, Width: place.Width, AlignRight: place.AlignRight,
		})
	}

	return columns
}
