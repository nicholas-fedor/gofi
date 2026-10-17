// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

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

// drawArtistsColumn draws one column of the Artists view: its header with the count at the
// right, the rule below it, and its lines. The header and the rule of the column in focus take
// the accent color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - pal: the styles to draw with.
func drawArtistsColumn(cv *canvas.Canvas, col *artistsColumn, pal *style.Palette) {
	area := &col.area
	title, rule := theme.TextMuted, theme.Border

	if col.mark == artistsSelected {
		title, rule = theme.Accent, theme.Accent
	}

	inner, end := area.Col+artistsInset, area.Col+area.Width-artistsInset
	used := cv.Text(inner, area.Row, canvas.Fit(col.title, end-inner), pal.Style(title, theme.Background, true), -1)
	count := canvas.Fit(col.count, max(end-inner-used-1, 0))

	cv.Text(end-canvas.Width(count), area.Row, count, pal.Style(theme.TextDim, theme.Background, false), -1)
	style.DrawRule(cv, area.Col, area.Row+1, area.Width, pal.Style(rule, theme.Background, false))

	for i := range min(len(col.lines), area.Height-table.HeaderRows) {
		drawArtistsLine(cv, col, i, pal)
	}
}

// drawArtistsLine draws one line of a column: its note, or its values with the cursor highlight
// on the cursor row and the playing marker before a playing track.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - i: the position of the line in the column's lines.
//   - pal: the styles to draw with.
func drawArtistsLine(cv *canvas.Canvas, col *artistsColumn, i int, pal *style.Palette) {
	area := &col.area
	row := area.Row + table.HeaderRows + i
	line := &col.lines[i]

	if line.gap != artistsNoGap {
		note := artistsNote(line.gap, col.loading, pal)
		drawArtistsNote(cv, area.Col+artistsInset, row, area.Width-artistsInset*style.BorderCells, note)

		return
	}

	mark := artistsPlain
	if i == col.cursor {
		mark = col.mark
	}

	if mark != artistsPlain {
		cv.Fill(area.Col, row, area.Width, 1, artistsStyle(artistsCellPrimary, line, mark, pal))
	}

	if mark == artistsSelected {
		table.MarkCursor(cv, primaryCol(col), row)
	}

	switch {
	case line.playing:
		cv.Text(area.Col, row, style.GlyphPlaying, artistsStyle(artistsCellNumber, line, mark, pal), 1)
	case line.favorite:
		cv.Text(area.Col, row, style.GlyphFavorite, artistsMarkStyle(mark, pal), 1)
	default:
		// The marker cell stays blank.
	}

	for j, cell := range col.cells[:min(len(col.cells), len(line.cells))] {
		text := canvas.Fit(line.cells[j], cell.width)

		start := cell.col
		if cell.alignRight {
			start += cell.width - canvas.Width(text)
		}

		cv.Text(start, row, text, artistsStyle(cell.kind, line, mark, pal), cell.width)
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
func primaryCol(col *artistsColumn) int {
	for _, cell := range col.cells {
		if cell.kind == artistsCellPrimary {
			return cell.col
		}
	}

	return col.area.Col + artistsInset
}

// artistsMarkStyle returns the style of a favorite's mark: the accent on the line's background,
// or the selection's text on the cursor row of the column in focus.
//
// Parameters:
//   - mark: how the line stands out.
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: the style.
func artistsMarkStyle(mark artistsHighlight, pal *style.Palette) canvas.Style {
	switch mark {
	case artistsSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, false)
	case artistsTrail:
		return pal.Style(theme.Accent, theme.SurfaceAlt, false)
	default:
		return pal.Style(theme.Accent, theme.Background, false)
	}
}

// drawArtistsNote draws the segments of a note one after another, cut to width cells.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first cell of the note.
//   - row: the canvas row to draw on.
//   - width: the most cells the note takes.
//   - note: the segments of the note.
func drawArtistsNote(cv *canvas.Canvas, col, row, width int, note []style.Segment) {
	for _, seg := range note {
		if width <= 0 {
			return
		}

		used := cv.Text(col, row, canvas.Fit(seg.Text, width), seg.Style, width)

		col, width = col+used, width-used
	}
}

// artistsGapLine returns a line that shows a note in place of a row.
//
// Parameters:
//   - gap: the note.
//
// Returns:
//   - artistsLine: the line.
func artistsGapLine(gap artistsGap) artistsLine {
	return artistsLine{cells: nil, gap: gap, playing: false, pending: false, favorite: false}
}

// artistsNote returns the note a line shows in place of a row. The loading note is the
// glyph and what loads, as the Albums tab's is. The failure note names the key that loads the
// source again. The notes for a source that cannot list its artists and for one that has none
// are dim, as a source out of search is in the Search view.
//
// Parameters:
//   - gap: the note.
//   - loading: what loads in the line's column, such as artistsLoadingArtists.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for artistsNoGap.
func artistsNote(gap artistsGap, loading string, pal *style.Palette) []style.Segment {
	switch gap {
	case artistsGapLoading:
		return []style.Segment{
			{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: loading + style.GlyphPending},
		}
	case artistsGapFailed:
		return []style.Segment{
			{Style: pal.Style(theme.Error, theme.Background, false), Text: style.GlyphFailed + table.FailedCopy},
			{Style: pal.Style(theme.TextDim, theme.Background, false), Text: style.Separator},
			{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: keymap.Refresh},
		}
	case artistsGapUnlisted:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: artistsUnlistedCopy}}
	case artistsGapEmpty:
		return []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: artistsEmptyCopy}}
	default:
		return nil
	}
}

// artistsStyle returns the style of a value of a line. The cursor row of the column in focus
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
func artistsStyle(kind artistsCellKind, line *artistsLine, mark artistsHighlight, pal *style.Palette) canvas.Style {
	primary := kind == artistsCellPrimary
	background, text := theme.Background, theme.Text

	switch mark {
	case artistsSelected:
		return pal.Style(theme.SelectionFg, theme.SelectionBg, primary)
	case artistsTrail:
		background = theme.SurfaceAlt
	default:
		// Other rows keep the panel background.
	}

	switch {
	case kind == artistsCellMuted:
		text = theme.TextMuted
	case line.playing:
		text = theme.Playing
	case line.pending:
		text = theme.TextDim
	default:
		// Names, titles and numbers keep the body text.
	}

	return pal.Style(text, background, primary && (mark == artistsTrail || line.playing))
}

// artistsTrackLine returns the line of a track: the number the album detail gives it, its title
// and its length, which is left out when unknown. The track plays when the current item is the
// track itself, on its source.
//
// Parameters:
//   - number: the track's number, such as 6 or 2-3 on an album of several discs.
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - artistsLine: the line.
func artistsTrackLine(number string, track *sources.Track, playing *playback.Item) artistsLine {
	length := ""
	if track.Duration > 0 {
		length = format.Clock(track.Duration)
	}

	return artistsLine{
		cells:    []string{number, track.Title, length},
		gap:      artistsNoGap,
		playing:  playing.Ref != "" && playing.Source == track.Source && playing.Ref == track.Ref,
		pending:  false,
		favorite: false,
	}
}

// artistsWindowLines returns the visible lines of a column whose rows load page by page.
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
//   - []artistsLine: the lines, from the first visible one down.
func artistsWindowLines[T any](win *paging.Window[T], first, visible int, line func(row *T) artistsLine) []artistsLine {
	length, more := win.Length()
	lines := make([]artistsLine, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		row, ok := win.Row(i)

		switch {
		case ok:
			lines = append(lines, line(&row))
		case i >= length && !more:
			return lines
		case win.Err() != nil:
			return append(lines, artistsGapLine(artistsGapFailed))
		case length == 0:
			return append(lines, artistsGapLine(artistsGapLoading))
		default:
			pending := artistsLine{
				cells: []string{style.GlyphPending}, gap: artistsNoGap, playing: false, pending: true, favorite: false,
			}

			lines = append(lines, pending)
		}
	}

	return lines
}
