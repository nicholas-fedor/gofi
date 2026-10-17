// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// drawColumn draws one column of the Artists view: its header with the count at the
// right, the rule below it, and its lines. The header and the rule of the column in focus take
// the accent color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - pal: the styles to draw with.
func drawColumn(cv *canvas.Canvas, col *column, pal *style.Palette) {
	area := &col.area
	title, rule := theme.TextMuted, theme.Border

	if col.mark == markSelected {
		title, rule = theme.Accent, theme.Accent
	}

	inner, end := area.Col+inset, area.Col+area.Width-inset
	used := cv.Text(inner, area.Row, canvas.Fit(col.title, end-inner), pal.Style(title, theme.Background, true), -1)
	count := canvas.Fit(col.count, max(end-inner-used-1, 0))

	cv.Text(end-canvas.Width(count), area.Row, count, pal.Style(theme.TextDim, theme.Background, false), -1)
	style.DrawRule(cv, area.Col, area.Row+1, area.Width, pal.Style(rule, theme.Background, false))

	for i := range min(len(col.lines), area.Height-table.HeaderRows) {
		drawLine(cv, col, i, pal)
	}
}

// drawLine draws one line of a column: its note, or its values with the cursor highlight
// on the cursor row and the playing marker before a playing track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - i: the position of the line in the column's lines.
//   - pal: the styles to draw with.
func drawLine(cv *canvas.Canvas, col *column, i int, pal *style.Palette) {
	area := &col.area
	row := area.Row + table.HeaderRows + i
	line := &col.lines[i]

	if line.gap != gapNone {
		note := noteOf(line.gap, col.loading, pal)
		drawNote(cv, area.Col+inset, row, area.Width-inset*style.BorderCells, note)

		return
	}

	mark := markPlain
	if i == col.cursor {
		mark = col.mark
	}

	if mark != markPlain {
		cv.Fill(area.Col, row, area.Width, 1, cellStyle(cellPrimary, line, mark, pal))
	}

	if mark == markSelected {
		table.MarkCursor(cv, primaryCol(col), row)
	}

	switch {
	case line.playing:
		cv.Text(area.Col, row, style.GlyphPlaying, cellStyle(cellNumber, line, mark, pal), 1)
	case line.favorite:
		cv.Text(area.Col, row, style.GlyphFavorite, markStyle(mark, pal), 1)
	default:
		// The marker cell stays blank.
	}

	for j, cell := range col.cells[:min(len(col.cells), len(line.cells))] {
		text := canvas.Fit(line.cells[j], cell.width)

		start := cell.col
		if cell.alignRight {
			start += cell.width - canvas.Width(text)
		}

		cv.Text(start, row, text, cellStyle(cell.kind, line, mark, pal), cell.width)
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
func primaryCol(col *column) int {
	for _, cell := range col.cells {
		if cell.kind == cellPrimary {
			return cell.col
		}
	}

	return col.area.Col + inset
}

// markStyle returns the style of a favorite's mark: the accent on the line's background,
// or the selection's text on the cursor row of the column in focus.
//
// Parameters:
//   - mark: how the line stands out.
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: the style.
func markStyle(mark highlight, pal *style.Palette) canvas.Style {
	switch mark {
	case markSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, false)
	case markTrail:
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

// gapLine returns a line that shows a note in place of a row.
//
// Parameters:
//   - gap: the note.
//
// Returns:
//   - columnLine: the line.
func gapLine(gap gapKind) columnLine {
	return columnLine{cells: nil, gap: gap, playing: false, pending: false, favorite: false}
}

// noteOf returns the note a line shows in place of a row. The loading note is the
// glyph and what loads, as the Albums tab's is. The failure note names the key that loads the
// source again. The notes for a source that cannot list its artists and for one that has none
// are dim, as a source out of search is in the Search view.
//
// Parameters:
//   - gap: the note.
//   - loading: what loads in the line's column, such as loadingArtists.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for gapNone.
func noteOf(gap gapKind, loading string, pal *style.Palette) []style.Segment {
	switch gap {
	case gapLoading:
		return []style.Segment{
			{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: loading + style.GlyphPending},
		}
	case gapFailed:
		return []style.Segment{
			{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + table.FailedCopy},
			{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: keymap.Refresh},
		}
	case gapUnlisted:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: unlistedCopy}}
	case gapEmpty:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: emptyCopy}}
	default:
		return nil
	}
}

// cellStyle returns the style of a value of a line. The cursor row of the column in focus
// takes the selection, with its name or title bold. The cursor row of a column left of the
// focus keeps its colors on the alternate surface, with its name bold. A playing track takes
// the playing color in its marker, number and title, with the title bold, and a row still
// loading is dim. Years and lengths are muted away from the selection. The playing title and
// the muted years and lengths match the Albums, Tracks, Queue and album detail boards, where
// the Artists board draws a regular title and dim years and lengths.
//
// Parameters:
//   - kind: how the value is drawn.
//   - line: the line.
//   - mark: how the line stands out.
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: the style.
func cellStyle(kind cellKind, line *columnLine, mark highlight, pal *style.Palette) canvas.Style {
	primary := kind == cellPrimary
	background, text := theme.Background, theme.Text

	switch mark {
	case markSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, primary)
	case markTrail:
		background = theme.SurfaceAlt
	default:
		// Other rows keep the panel background.
	}

	switch {
	case kind == cellMuted:
		text = theme.TextMuted
	case line.playing:
		text = theme.Playing
	case line.pending:
		text = theme.TextDim
	default:
		// Names, titles and numbers keep the body text.
	}

	return pal.Style(text, background, primary && (mark == markTrail || line.playing))
}

// trackLine returns the line of a track: the number the album detail gives it, its title
// and its length, which is left out when unknown. The track plays when the current item is the
// track itself, on its source.
//
// Parameters:
//   - number: the track's number, such as 6 or 2-3 on an album of several discs.
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - columnLine: the line.
func trackLine(number string, track *sources.Track, playing *playback.Item) columnLine {
	length := ""
	if track.Duration > 0 {
		length = format.Clock(track.Duration)
	}

	return columnLine{
		cells:    []string{number, track.Title, length},
		gap:      gapNone,
		playing:  playing.Ref != "" && playing.Source == track.Source && playing.Ref == track.Ref,
		pending:  false,
		favorite: false,
	}
}

// windowLines returns the visible lines of a column whose rows load page by page.
//
// A loaded row shows its values. A row still loading shows a dim ellipsis. While nothing has
// loaded, one line says the column is loading. After a failure, the first line that did not
// load says so, and the lines after it stay blank. Lines past the end of the listing stay blank.
//
// Parameters:
//   - win: the listing.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - line: returns the line of a loaded row.
//
// Returns:
//   - []columnLine: the lines, from the first visible one down.
func windowLines[T any](win *paging.Window[T], first, visible int, line func(row *T) columnLine) []columnLine {
	length, more := win.Length()
	lines := make([]columnLine, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		row, ok := win.Row(i)

		switch {
		case ok:
			lines = append(lines, line(&row))
		case i >= length && !more:
			return lines
		case win.Err() != nil:
			return append(lines, gapLine(gapFailed))
		case length == 0:
			return append(lines, gapLine(gapLoading))
		default:
			pending := columnLine{
				cells: []string{style.GlyphPending}, gap: gapNone, playing: false, pending: true, favorite: false,
			}

			lines = append(lines, pending)
		}
	}

	return lines
}
