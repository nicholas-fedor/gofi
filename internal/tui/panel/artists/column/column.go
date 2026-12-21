// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package column

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// cellKind is how a value of a row is drawn.
type cellKind int

// highlight is how a row of a column stands out.
type highlight int

// gapKind is why a line of a column shows no row.
type gapKind int

// CellPlace is where one value of a row goes in a column of the Artists view, and how it is drawn.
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

// Line is one line of a column, which is a loaded row, a row still loading, or a note in place of
// the rows that did not load.
type Line struct {
	// Cells are the row's values, in the order of the column's cells.
	Cells []string
	// Gap is the note the line shows in place of a row, or none for a line that shows a row. A
	// line with a note never takes the cursor highlight.
	Gap gapKind
	// Playing marks the track being heard.
	Playing bool
	// Pending marks a row that is still loading.
	Pending bool
	// Favorite marks a row that is a favorite, whose marker cell shows the favorite's mark while it
	// shows no playing marker.
	Favorite bool
}

// Column is what drawing one column of the Artists view needs.
type Column struct {
	// Bar names the column's scrollbar in its [scrollbar.Zone].
	Bar any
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
	// Area is the column's cells, from its header down to the last row its divider is drawn in.
	Area layout.Rect
	// First is the place in the column's listing of the row the first line shows.
	First int
	// Total is how many rows the column's listing holds, or has loaded while more may follow.
	Total int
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
	// MarkTrail is the cursor row of a column left of the focus, which shows the way to the focus.
	MarkTrail
	// MarkSelected is the cursor row of the column in focus.
	MarkSelected
)

// Notes a line shows in place of a row.
const (
	// GapNone is a line that shows a row.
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
	// TitleInset is where the track title starts in the Tracks column, past the marker, the number,
	// and two spaces.
	TitleInset = 5
	// unlistedCopy says the source cannot list its artists.
	unlistedCopy = "no artist list"
	// emptyCopy says the source has no artists, which no board shows.
	emptyCopy = "No artists yet"
)

// ListGaps are the lines a paged column shows where it has no row of its own to show:
//   - the loading note while nothing has loaded.
//   - the failure note in place of the first row that did not load.
//   - a line without values for each row still loading, drawn as bars.
//
// An empty listing shows no line.
var ListGaps = list.Gaps[Line]{
	Loading: GapLine(GapLoading),
	Failed:  GapLine(GapFailed),
	Pending: Line{Cells: nil, Gap: GapNone, Playing: false, Pending: true, Favorite: false},
	Empty:   nil,
	Last:    nil,
}

// DrawColumn draws one column of the Artists view, with its header and the count at its right, the
// rule below it, its lines, and its scrollbar.
//
// The header and the rule of the column in focus take the accent color. The rule and the cursor row
// stop short of the last column, where the scrollbar runs while the listing has more rows than
// show.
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
	style.DrawRule(cv, area.Col, area.Row+1, area.Width-1, pal.Style(rule, theme.Background, false))

	visible := area.Height - table.HeaderRows

	for i := range min(len(col.Lines), visible) {
		drawLine(cv, col, i, pal)
	}

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: col.Bar, Track: table.Gutter(area), First: col.First, Visible: visible, Total: col.Total,
		Focused: col.Mark == MarkSelected,
	}, pal)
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

// TrackLine returns the line of a track. It has the number the album detail gives it, its title,
// and its length, which is left out when unknown. The track plays when the current item is the
// track itself, on its source.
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
