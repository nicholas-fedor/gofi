// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package column

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// cellKind is how a value of a row is drawn.
type cellKind int

// highlight is how a row of a column stands out.
type highlight int

// gapKind is why a line of a column holds no row.
type gapKind int

// CellPlace is where one value of a row goes in a column of the Artists view, and how it is
// drawn.
type CellPlace struct {
	// Col is the first cell of the value.
	Col int
	// Width is the most cells the value takes.
	Width int
	// Kind is how the value is drawn.
	Kind cellKind
	// AlignRight right-aligns the value within Width.
	AlignRight bool
}

// Line is one line of a column: a loaded row, a row still loading, or a note in place of the rows
// that did not load.
type Line struct {
	// Cells are the row's values, in the order of the column's cells.
	Cells []string
	// Gap is the note the line shows in place of a row, or none for a line that holds a row. A
	// line with a note never takes the cursor highlight.
	Gap gapKind
	// Playing marks the track being heard.
	Playing bool
	// Pending marks a row that is still loading.
	Pending bool
	// Favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while
	// it shows no playing marker.
	Favorite bool
}

// Column is what drawing one column of the Artists view needs.
type Column struct {
	// Title is the header text.
	Title string
	// Count follows the header at the right of the column.
	Count string
	// Loading says what loads while the column's first rows load, such as " loading artists".
	Loading string
	// Cells place the values of each row.
	Cells []CellPlace
	// Lines are the visible lines, from the top one down.
	Lines []Line
	// Area holds the column's cells, from its header down to the last row its divider reaches.
	Area layout.Rect
	// First is the place in the column's listing of the row the first line shows.
	First int
	// Cursor is the position of the cursor row in Lines, which may fall outside them.
	Cursor int
	// Mark is how the cursor row stands out, or the look of a row away from the cursor for no
	// cursor.
	Mark highlight
}

// How the values of a row are drawn.
const (
	// CellPrimary is a name or a title.
	CellPrimary cellKind = iota + 1
	// CellNumber is a track number, which takes the playing color with the title.
	CellNumber
	// CellMuted is a year or a length, which is muted as in the Albums and Tracks tables.
	CellMuted
)

// How a row stands out.
const (
	// MarkPlain is a row away from the cursor. It is also the cursor row of a column right of the
	// focus, which previews the row picked to its left.
	MarkPlain highlight = iota + 1
	// MarkTrail is the cursor row of a column left of the focus, the way to the focus.
	MarkTrail
	// MarkSelected is the cursor row of the column in focus.
	MarkSelected
)

// Notes a line shows in place of a row.
const (
	// GapNone is a line that holds a row.
	GapNone gapKind = iota
	// GapLoading says the column's first rows are loading.
	GapLoading
	// GapFailed says the rows from the line on failed to load.
	GapFailed
	// GapUnlisted says the source cannot list its artists.
	GapUnlisted
	// GapEmpty says the source has no artists.
	GapEmpty
)

// Column layout, from the Artists view's 120x36 design board, and the copy of the notes for a
// source without artists.
const (
	// Inset is how far a column's text keeps from its left and right edges.
	Inset = 1
	// NumberWidth is the width of the track number, after the playing marker.
	NumberWidth = 2
	// TitleInset is where the track title starts in the Tracks column, past the marker, the
	// number and two spaces.
	TitleInset = 5
	// unlistedCopy says the source cannot list its artists.
	unlistedCopy = "no artist list"
	// emptyCopy says the source has no artists. No board shows it.
	emptyCopy = "No artists yet"
)

// ListGaps are the lines a paged column shows where it has no row of its own to show:
//   - the loading note while nothing has loaded.
//   - the failure note in place of the first row that did not load.
//   - a dim ellipsis for each row still loading.
//
// A listing that holds nothing shows no line.
var ListGaps = list.Gaps[Line]{
	Loading: GapLine(GapLoading),
	Failed:  GapLine(GapFailed),
	Pending: Line{Cells: []string{style.GlyphPending}, Gap: GapNone, Playing: false, Pending: true, Favorite: false},
	Empty:   nil,
	Last:    nil,
}

// DrawColumn draws one column of the Artists view: its header with the count at the right, the
// rule below it, and its lines. The header and the rule of the column in focus take the accent
// color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the column.
//   - pal: the styles to draw with.
func DrawColumn(cv *canvas.Canvas, col *Column, pal *style.Palette) {
	area := &col.Area
	title, rule := theme.TextMuted, theme.Border

	if col.Mark == MarkSelected {
		title, rule = theme.Accent, theme.Accent
	}

	inner, end := area.Col+Inset, area.Col+area.Width-Inset
	used := cv.Text(inner, area.Row, canvas.Fit(col.Title, end-inner), pal.Style(title, theme.Background, true), -1)
	count := canvas.Fit(col.Count, max(end-inner-used-1, 0))

	cv.Text(end-canvas.Width(count), area.Row, count, pal.Style(theme.TextDim, theme.Background, false), -1)
	style.DrawRule(cv, area.Col, area.Row+1, area.Width, pal.Style(rule, theme.Background, false))

	for i := range min(len(col.Lines), area.Height-table.HeaderRows) {
		drawLine(cv, col, i, pal)
	}
}

// GapLine returns a line that shows a note in place of a row.
//
// Parameters:
//   - gap: the note.
//
// Returns:
//   - Line: the line.
func GapLine(gap gapKind) Line {
	return Line{Cells: nil, Gap: gap, Playing: false, Pending: false, Favorite: false}
}

// TrackLine returns the line of a track: the number the album detail gives it, its title and its
// length, which is left out when unknown. The track plays when the current item is the track
// itself, on its source.
//
// Parameters:
//   - number: the track's number, such as 6 or 2-3 on an album of several discs.
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - Line: the line.
func TrackLine(number string, track *catalog.Track, playing *queue.Item) Line {
	length := ""
	if track.Duration > 0 {
		length = format.Clock(track.Duration)
	}

	return Line{
		Cells:    []string{number, track.Title, length},
		Gap:      GapNone,
		Playing:  playing.IsTrack(track),
		Pending:  false,
		Favorite: false,
	}
}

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

	if line.Gap != GapNone {
		note := noteOf(line.Gap, col.Loading, pal)
		drawNote(cv, area.Col+Inset, row, area.Width-Inset*style.BorderCells, note)

		return
	}

	mark := MarkPlain
	if i == col.Cursor {
		mark = col.Mark
	}

	if mark != MarkPlain {
		cv.Fill(area.Col, row, area.Width, 1, cellStyle(CellPrimary, line, mark, pal))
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
		// The marker cell stays blank.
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
// loads, as the Albums tab's is. The failure note names the key that loads the source again. The
// notes for a source that cannot list its artists and for one that has none are dim, as a source
// out of search is in the Search view.
//
// Parameters:
//   - gap: the note.
//   - loading: what loads in the line's column, such as " loading artists".
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the note, or nil for a line that holds a row.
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
