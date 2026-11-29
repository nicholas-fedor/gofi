// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// gofiPalette returns the palette of the default built-in theme.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// terminalPalette returns the palette of the built-in Terminal theme, which draws with the
// terminal's own colors.
func terminalPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	th, err := theme.Resolve(themes, theme.Terminal().ID, theme.Dark)
	require.NoError(t, err)

	p := style.New(th)

	return &p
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

// TestDrawStaysInArea covers areas of every size, down to one cell. The overlay never draws
// outside its area. An area too small for the box only dims the screen.
func TestDrawStaysInArea(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	for width := 1; width <= 100; width += 3 {
		for height := 1; height <= 32; height++ {
			area := layout.Rect{Col: 2, Row: 1, Width: width, Height: height}
			cv := canvas.New(width+4, height+2, pal.Base)

			for row := range height + 2 {
				cv.Text(0, row, strings.Repeat("x", width+4), pal.Text, -1)
			}

			Draw(cv, &area, boardGroups(), pal)

			outside := outsideArea(cv.Plain(), &area)
			assert.Equal(t, strings.Repeat("x", len([]rune(outside))), outside, "area %dx%d", width, height)
		}
	}

	cv := canvas.New(4, 2, pal.Base)

	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 4, Height: 2}, boardGroups(), pal)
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

// TestDimmerTerminal covers the dimmed style of each kind of cell under the Terminal theme. Its
// text and backgrounds are the terminal's default, nil in a style. Default text dims to bright
// black like any theme color. The bright black cursor row turns to the default background of
// surface-alt. The art tile shares the cursor row's bright black but keeps it, as does the note
// drawn on it.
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
