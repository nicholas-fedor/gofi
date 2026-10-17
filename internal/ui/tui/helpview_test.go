// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// helpBoardBox returns where the help overlay board draws the overlay, border included.
func helpBoardBox() layout.Rect {
	return layout.Rect{Col: 14, Row: 7, Width: 92, Height: 16}
}

// helpBoardArea returns the area the overlay centers in on the board: the window above the
// player.
func helpBoardArea() layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}
}

// helpFrame returns the rows of the help overlay board's text frame.
func helpFrame(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", "help-overlay-120x36.txt"))
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// cutRows returns the part of each row inside box. The rows hold one cell per rune.
func cutRows(rows []string, box layout.Rect) []string {
	cut := make([]string, 0, box.Height)

	for _, row := range rows[box.Row : box.Row+box.Height] {
		cut = append(cut, string([]rune(row)[box.Col:box.Col+box.Width]))
	}

	return cut
}

// seedCanvas returns a canvas holding rows in the text style, with box filled with # so that
// only drawing can put the board's cells there.
func seedCanvas(rows []string, box layout.Rect, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(canvas.Width(rows[0]), len(rows), pal.Base)

	for i, row := range rows {
		cv.Text(0, i, row, pal.Text, -1)
	}

	for row := box.Row; row < box.Row+box.Height; row++ {
		cv.Text(box.Col, row, strings.Repeat("#", box.Width), pal.Text, -1)
	}

	return cv
}

// outsideArea returns the cells of a plain canvas that lie outside an area, row by row. The
// canvas holds one cell per rune.
func outsideArea(plain string, area *layout.Rect) string {
	var out strings.Builder

	for i, row := range strings.Split(plain, "\n") {
		cells := []rune(row)
		if i < area.Row || i >= area.Row+area.Height {
			out.WriteString(row)

			continue
		}

		out.WriteString(string(cells[:area.Col]) + string(cells[area.Col+area.Width:]))
	}

	return out.String()
}

// TestDrawHelpBoard covers the overlay at 120x36: centered above the player, every cell of its
// region matches the board, and the screen around it keeps its characters, which the board
// shows dimmed.
func TestDrawHelpBoard(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	frame := helpFrame(t)
	box, area := helpBoardBox(), helpBoardArea()
	cv := seedCanvas(frame, box, pal)

	require.Len(t, frame, 36)
	require.NotEqual(t, cutRows(frame, box), cutRows(strings.Split(cv.Plain(), "\n"), box))

	drawHelp(cv, &area, helpGroups(), pal)

	got := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, cutRows(frame, box), cutRows(got, box), "the overlay region")
	assert.Equal(t, frame, got, "the whole frame")
}

// TestDrawHelpStyles covers the colors of the overlay, as the board draws them, and of the
// dimmed screen behind it.
func TestDrawHelpStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	frame := helpFrame(t)
	area := helpBoardArea()
	cv := seedCanvas(frame, helpBoardBox(), pal)

	const cursorRow = 6

	art := color.RGBA{R: 99, G: 77, B: 50, A: 255}

	cv.Fill(0, cursorRow, 120, 1, pal.Cursor)
	cv.Text(1, 32, "▀", canvas.Style{FG: art, BG: art}, 1)
	cv.Fill(2, 32, 1, 1, pal.Art)

	drawHelp(cv, &area, helpGroups(), pal)

	// tests lists cells with the style the board gives them.
	tests := []struct {
		// name names the cell.
		name string
		// want is the style of the cell.
		want canvas.Style
		// col is the column of the cell.
		col int
		// row is the row of the cell.
		row int
	}{
		{name: "corner", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 14, row: 7},
		{name: "side", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 105, row: 12},
		{name: "title", want: pal.Style(theme.Accent, theme.Surface, true), col: 17, row: 7},
		{name: "heading", want: pal.Style(theme.TextDim, theme.Surface, true), col: 47, row: 9},
		{name: "key", want: pal.Style(theme.Accent, theme.Surface, true), col: 77, row: 17},
		{name: "description", want: pal.Style(theme.TextMuted, theme.Surface, false), col: 57, row: 12},
		{name: "blank", want: pal.Style(theme.Text, theme.Surface, false), col: 60, row: 18},
		{name: "mouse line", want: pal.Style(theme.TextDim, theme.Surface, false), col: 17, row: 21},
		{name: "close hint", want: pal.Style(theme.TextDim, theme.Surface, false), col: 95, row: 21},
		{name: "dimmed text", want: pal.Style(theme.TextDim, theme.Background, false), col: 3, row: 3},
		{name: "dimmed cursor row", want: pal.Style(theme.TextDim, theme.SurfaceAlt, false), col: 110, row: cursorRow},
		{name: "cover art", want: canvas.Style{FG: art, BG: art}, col: 1, row: 32},
		{name: "art placeholder", want: pal.Art, col: 2, row: 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, cv.StyleAt(tt.col, tt.row))
		})
	}
}

// TestDrawHelpCompact covers the overlay at 80x24, inside the compact layout's main panel: the
// board's three columns are too wide, so they pack closer, with a single cell between them, the
// close hint takes a line of its own under the mouse line, and the panel, too short for the
// whole box, leaves out the blank rows above the footer and below the top border, so every key
// shows.
func TestDrawHelpCompact(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(80, 24, pal.Base)
	area := dialogArea(80, 24)
	box := layout.Rect{Col: 1, Row: 3, Width: 77, Height: 15}

	drawHelp(cv, &area, helpGroups(), pal)

	assert.Equal(t, []string{
		"╭─ Keyboard shortcuts ──────────────────────────────────────────────────────╮",
		"│  GLOBAL                 PLAYBACK                  LISTS                   │",
		"│                                                                           │",
		"│  ?       this help      space   play / pause      ↑↓ j k  move            │",
		"│  /       search         n  p    next / prev track enter   open / play     │",
		"│  1–7     library views  ← →     seek ±5 s         a       add to queue    │",
		"│  tab     next panel     + −     volume            A       add album       │",
		"│  q       quit           s  r    shuffle / repeat  v       list / grid     │",
		"│  ctrl+r  refresh source m       mute              esc     back            │",
		"│  ctrl+s  source menu                              [ ]     change source   │",
		"│  ctrl+o  sort menu                                *       favorite        │",
		"│                                                   P       add to playlist │",
		"│  Mouse: click selects · double-click plays · scroll                       │",
		"│  click the bar to seek                                          esc close │",
		"╰───────────────────────────────────────────────────────────────────────────╯",
	}, cutRows(strings.Split(cv.Plain(), "\n"), box))
}

// TestDrawHelpStaysInArea covers areas of every size, down to one cell: the overlay never draws
// outside its area, and an area too small for the box only dims the screen.
func TestDrawHelpStaysInArea(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	for width := 1; width <= 100; width += 3 {
		for height := 1; height <= 32; height++ {
			area := layout.Rect{Col: 2, Row: 1, Width: width, Height: height}
			cv := canvas.New(width+4, height+2, pal.Base)

			for row := range height + 2 {
				cv.Text(0, row, strings.Repeat("x", width+4), pal.Text, -1)
			}

			drawHelp(cv, &area, helpGroups(), pal)

			outside := outsideArea(cv.Plain(), &area)
			assert.Equal(t, strings.Repeat("x", len([]rune(outside))), outside, "area %dx%d", width, height)
		}
	}

	cv := canvas.New(4, 2, pal.Base)

	drawHelp(cv, &layout.Rect{Col: 0, Row: 0, Width: 4, Height: 2}, helpGroups(), pal)
	assert.Equal(t, "    \n    ", cv.Plain(), "no room for the box")
}

// TestDimmer covers the dimmed style of each kind of cell behind the overlay.
func TestDimmer(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dim := dimmer(pal)
	art := color.RGBA{R: 1, G: 2, B: 3, A: 255}

	// tests lists each style with its dimmed style.
	tests := []struct {
		// name names the case.
		name string
		// style is the style before dimming.
		style canvas.Style
		// want is the style after.
		want canvas.Style
	}{
		{name: "text", style: pal.Title, want: pal.Style(theme.TextDim, theme.Background, true)},
		{name: "accent", style: pal.Accent, want: pal.Dim},
		{
			name: "surface", style: pal.Style(theme.TextMuted, theme.Surface, false),
			want: pal.Style(theme.TextDim, theme.Surface, false),
		},
		{name: "cursor", style: pal.CursorBold, want: pal.Style(theme.TextDim, theme.SurfaceAlt, true)},
		{
			name: "accent background", style: pal.Style(theme.AccentFg, theme.Accent, false),
			want: pal.Style(theme.TextDim, theme.SurfaceAlt, false),
		},
		{name: "art placeholder", style: pal.Art, want: pal.Art},
		{name: "cover art", style: canvas.Style{FG: art, BG: art}, want: canvas.Style{FG: art, BG: art}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, dim(tt.style))
		})
	}
}

// TestDimmerTerminal covers the dimmed style of each kind of cell under the Terminal theme,
// whose text and backgrounds are the terminal's default, nil in a style: default text dims to
// bright black like any theme color, and the bright black cursor row turns to the default
// background of surface-alt. The art tile shares the cursor row's bright black but keeps it, as
// does the note drawn on it.
func TestDimmerTerminal(t *testing.T) {
	t.Parallel()

	pal := terminalPalette(t)
	dim := dimmer(pal)
	art := color.RGBA{R: 1, G: 2, B: 3, A: 255}

	// tests lists each style with its dimmed style.
	tests := []struct {
		// name names the case.
		name string
		// style is the style before dimming.
		style canvas.Style
		// want is the style after.
		want canvas.Style
	}{
		{name: "default text", style: pal.Text, want: canvas.Style{FG: ansi.BrightBlack}},
		{name: "bold title", style: pal.Title, want: canvas.Style{FG: ansi.BrightBlack, Bold: true}},
		{name: "accent", style: pal.Accent, want: canvas.Style{FG: ansi.BrightBlack}},
		{name: "cursor", style: pal.CursorBold, want: canvas.Style{FG: ansi.BrightBlack, Bold: true}},
		{
			name: "accent background", style: pal.Style(theme.AccentFg, theme.Accent, true),
			want: canvas.Style{FG: ansi.BrightBlack, Bold: true},
		},
		{name: "art placeholder", style: pal.Art, want: canvas.Style{FG: ansi.BrightBlack, BG: ansi.BrightBlack}},
		{
			name: "note on the art", style: pal.Style(theme.TextDim, theme.ArtPlaceholder, false),
			want: canvas.Style{FG: ansi.BrightBlack, BG: ansi.BrightBlack},
		},
		{name: "cover art", style: canvas.Style{FG: art, BG: art}, want: canvas.Style{FG: art, BG: art}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, dim(tt.style))
		})
	}
}
