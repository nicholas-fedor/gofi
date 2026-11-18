// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package column

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// artistsPanelRows draws one column of the Artists panel on a canvas that ends at the column's
// right edge and returns its plain rows.
//
// Parameters:
//   - t: the test.
//   - col: the column.
//
// Returns:
//   - []string: the rows of the canvas.
func artistsPanelRows(t *testing.T, col *Column) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(col.Area.Col+col.Area.Width, col.Area.Row+col.Area.Height, pal.Base)

	DrawColumn(cv, col, pal)

	return strings.Split(cv.Plain(), "\n")
}

// noteColumn returns a column 26 cells wide, as wide as the board's Artists column, that shows one
// note below its header.
//
// Parameters:
//   - title: the header text.
//   - loading: what loads in the column, such as " loading artists".
//   - gap: the note.
//
// Returns:
//   - *Column: the column.
func noteColumn(title, loading string, gap gapKind) *Column {
	return &Column{
		Title: title, Count: "", Loading: loading, Cells: nil, Lines: []Line{GapLine(gap)},
		Area: layout.Rect{Col: 0, Row: 0, Width: 26, Height: table.HeaderRows + 1}, First: 0, Cursor: 0,
		Mark: MarkSelected,
	}
}

// TestArtistsNotes covers the lines that hold no row:
//   - the loading note while the first page of artists loads.
//   - the failure note where it failed.
//   - the note for a source that cannot list its artists.
//   - the dim note for a source that has no artists.
func TestArtistsNotes(t *testing.T) {
	t.Parallel()

	// tests lists a note and the first line of the Artists column that shows it.
	tests := []struct {
		name string
		gap  gapKind
		line string
	}{
		{name: "loading", gap: GapLoading, line: " ◐ loading artists…       "},
		{name: "failed", gap: GapFailed, line: " × load failed · ctrl+r   "},
		{name: "unlisted", gap: GapUnlisted, line: " no artist list           "},
		{name: "empty", gap: GapEmpty, line: " No artists yet           "},
	}

	for _, tt := range tests {
		rows := artistsPanelRows(t, noteColumn("Artists", " loading artists", tt.gap))
		assert.Equal(t, tt.line, rows[table.HeaderRows], tt.name)
	}

	pal := designtest.Palette(t)
	assert.Equal(t, []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: emptyCopy}},
		noteOf(GapEmpty, "", pal))
}

// TestArtistsColumnNotes covers the Albums and Tracks columns saying what loads and what failed,
// and a note cut to its column.
func TestArtistsColumnNotes(t *testing.T) {
	t.Parallel()

	rows := artistsPanelRows(t, noteColumn("Tracks", table.LoadingTracks, GapLoading))
	assert.True(t, strings.HasPrefix(rows[table.HeaderRows], " ◐ loading tracks…"), rows[table.HeaderRows])

	rows = artistsPanelRows(t, noteColumn("Tracks", table.LoadingTracks, GapFailed))
	assert.True(t, strings.HasPrefix(rows[table.HeaderRows], " × load failed · ctrl+r"), rows[table.HeaderRows])

	rows = artistsPanelRows(t, noteColumn("Albums", " loading albums", GapLoading))
	assert.True(t, strings.HasPrefix(rows[table.HeaderRows], " ◐ loading albums…"), rows[table.HeaderRows])

	pal := designtest.Palette(t)
	cv := canvas.New(12, 1, pal.Base)
	drawNote(cv, 1, 0, 10, noteOf(GapFailed, "", pal))
	assert.Equal(t, " × load fa… ", cv.Plain())
	assert.Nil(t, noteOf(GapNone, "", pal))
}

// TestArtistsListGaps covers the lines a paged column shows where it has no row of its own:
//   - the loading note.
//   - the failure note.
//   - a dim ellipsis for a row still loading.
//   - no line for a listing that holds nothing.
func TestArtistsListGaps(t *testing.T) {
	t.Parallel()

	assert.Equal(t, GapLoading, ListGaps.Loading.Gap)
	assert.Equal(t, GapFailed, ListGaps.Failed.Gap)
	assert.Equal(t, []string{style.GlyphPending}, ListGaps.Pending.Cells)
	assert.True(t, ListGaps.Pending.Pending)
	assert.Empty(t, ListGaps.Empty)
}

// TestArtistsStyle covers the style of each kind of value on each kind of line, and of a
// favorite's mark: in the accent on the line's background, or in the selection's text on the
// cursor row of the column in focus.
func TestArtistsStyle(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	plain := Line{Cells: nil, Gap: GapNone, Playing: false, Pending: false, Favorite: false}
	playing := Line{Cells: nil, Gap: GapNone, Playing: true, Pending: false, Favorite: false}
	pending := Line{Cells: nil, Gap: GapNone, Playing: false, Pending: true, Favorite: false}

	// tests lists a value on a line and the colors and weight it takes.
	tests := []struct {
		name   string
		line   *Line
		kind   cellKind
		mark   highlight
		fg, bg theme.Token
		bold   bool
	}{
		{"plain name", &plain, CellPrimary, MarkPlain, theme.Text, theme.Background, false},
		{"plain year", &plain, CellMuted, MarkPlain, theme.TextMuted, theme.Background, false},
		{"pending", &pending, CellPrimary, MarkPlain, theme.TextDim, theme.Background, false},
		{"playing", &playing, CellPrimary, MarkPlain, theme.Playing, theme.Background, true},
		{"playing number", &playing, CellNumber, MarkPlain, theme.Playing, theme.Background, false},
		{"trail name", &plain, CellPrimary, MarkTrail, theme.Text, theme.SurfaceAlt, true},
		{"trail year", &plain, CellMuted, MarkTrail, theme.TextMuted, theme.SurfaceAlt, false},
		{"selected", &playing, CellPrimary, MarkSelected, theme.SelectionFg, theme.SelectionBg, true},
		{"selected year", &plain, CellMuted, MarkSelected, theme.SelectionFg, theme.SelectionBg, false},
	}

	for _, tt := range tests {
		assert.Equal(t, pal.Style(tt.fg, tt.bg, tt.bold), cellStyle(tt.kind, tt.line, tt.mark, pal), tt.name)
	}

	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), markStyle(MarkSelected, pal))
	assert.Equal(t, pal.Style(theme.Accent, theme.SurfaceAlt, false), markStyle(MarkTrail, pal))
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), markStyle(MarkPlain, pal))
}
