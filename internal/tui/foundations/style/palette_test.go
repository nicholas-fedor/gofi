// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestTerminalPaletteKeepsANSIColors covers New passing the Terminal theme's colors into the cell
// styles as they are. Each is an ANSI color or nil for the terminal's default, never an RGB
// approximation.
func TestTerminalPaletteKeepsANSIColors(t *testing.T) {
	t.Parallel()

	pal := terminalPalette(t)

	// tests lists each palette style with its colors.
	tests := []struct {
		// fg is the foreground color.
		fg color.Color
		// bg is the background color.
		bg color.Color
		// name names the style.
		name string
		// style is the palette style.
		style canvas.Style
	}{
		{name: "base", style: pal.Base, fg: nil, bg: nil},
		{name: "muted", style: pal.Muted, fg: nil, bg: nil},
		{name: "dim", style: pal.Dim, fg: ansi.BrightBlack, bg: nil},
		{name: "accent", style: pal.Accent, fg: ansi.Cyan, bg: nil},
		{name: "border", style: pal.Border, fg: ansi.BrightBlack, bg: nil},
		{name: "success", style: pal.Success, fg: ansi.Green, bg: nil},
		{name: "fill", style: pal.Fill, fg: ansi.Cyan, bg: nil},
		{name: "track", style: pal.Track, fg: ansi.BrightBlack, bg: nil},
		{name: "cursor", style: pal.CursorBold, fg: ansi.BrightWhite, bg: ansi.BrightBlack},
		{name: "art", style: pal.Art, fg: nil, bg: ansi.BrightBlack},
		{name: "button", style: pal.Style(theme.AccentFg, theme.Accent, true), fg: ansi.Black, bg: ansi.Cyan},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.fg, tt.style.FG)
			assert.Equal(t, tt.bg, tt.style.BG)
		})
	}
}

// TestOn covers the styles of a palette taking the background the palette is built on. The cursor
// rows and the art placeholder keep their own. It also covers a style for any other token pair.
func TestOn(t *testing.T) {
	t.Parallel()

	th := gofiPalette(t).Theme
	pal := On(th, theme.Surface)
	surface := th.Color(theme.Surface)

	for _, st := range []canvas.Style{pal.Base, pal.Text, pal.Title, pal.Muted, pal.Dim, pal.Accent, pal.Border, pal.Fill} {
		assert.Equal(t, surface, st.BG)
	}

	assert.True(t, pal.Title.Bold)
	assert.Equal(t, th.Color(theme.SelectionBg), pal.Cursor.BG)
	assert.Equal(t, th.Color(theme.ArtPlaceholder), pal.Art.BG)
	assert.False(t, pal.Blurred)

	button := pal.Style(theme.AccentFg, theme.Accent, true)
	assert.Equal(t, canvas.Style{
		FG: th.Color(theme.AccentFg), BG: th.Color(theme.Accent), Bold: true, Italic: false, Underline: false,
	}, button)
}

// TestLift covers the look of a hovered cell, a step lighter. The background takes the surface, the
// surface takes surface-alt, and a button on surface-alt takes accent text. Any other background
// keeps its look.
func TestLift(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	th := pal.Theme

	// tests lists each cell with how it lifts.
	tests := []struct {
		// name names the case.
		name string
		// bg is the cell's background.
		bg theme.Token
		// wantBG is the background it lifts to.
		wantBG theme.Token
		// wantFG is the text color it lifts to.
		wantFG theme.Token
	}{
		{name: "background", bg: theme.Background, wantBG: theme.Surface, wantFG: theme.Text},
		{name: "surface", bg: theme.Surface, wantBG: theme.SurfaceAlt, wantFG: theme.Text},
		{name: "button", bg: theme.SurfaceAlt, wantBG: theme.SurfaceAlt, wantFG: theme.Accent},
		{name: "cursor row", bg: theme.SelectionBg, wantBG: theme.SelectionBg, wantFG: theme.Text},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lifted := pal.Lift(pal.Style(theme.Text, tt.bg, true))

			assert.Equal(t, pal.Style(tt.wantFG, tt.wantBG, true), lifted)
			assert.Equal(t, th.Color(tt.wantBG), lifted.BG)
		})
	}
}

// TestCaretColor covers the color of the terminal's cursor, which is the accent of a theme with its
// own colors and none for the Terminal theme, whose accent is one of the terminal's palette colors.
func TestCaretColor(t *testing.T) {
	t.Parallel()

	gofi := gofiPalette(t)
	assert.Equal(t, gofi.Theme.Color(theme.Accent), gofi.CaretColor())
	assert.Nil(t, terminalPalette(t).CaretColor())
}

// TestDimmer covers the dimmed style of each kind of cell behind the help overlay and a dialog.
func TestDimmer(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dim := pal.Dimmer()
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

// TestDimmerTerminal covers the dimmed style of each kind of cell under the Terminal theme.
//
// Its text and backgrounds are the terminal's default, which are nil in a style. Default text dims
// to bright black like any theme color. The bright black cursor row turns to the default background
// of surface-alt. The art tile shares the cursor row's bright black but keeps it.
func TestDimmerTerminal(t *testing.T) {
	t.Parallel()

	pal := terminalPalette(t)
	dim := pal.Dimmer()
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

// gofiPalette returns the palette of the first built-in theme, the gofi theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Palette: the palette.
func gofiPalette(t *testing.T) *Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := New(themes[0])

	return &p
}

// terminalPalette returns the palette of the built-in Terminal theme, which draws with the
// terminal's own colors.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Palette: the palette.
func terminalPalette(t *testing.T) *Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	th, err := theme.Resolve(themes, theme.Terminal().ID, theme.Dark)
	require.NoError(t, err)

	p := New(th)

	return &p
}

// TestDrawUnfolded covers a cut text drawn in full. It runs from its cut on, in its color on
// surface-alt with a cell of surface-alt after it. It moves left where it would run past the edge.
func TestDrawUnfolded(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	alt := pal.Theme.Color(theme.SurfaceAlt)

	cv := canvas.New(12, 1, pal.Base)
	cv.FitText(2, 0, "Massive Attack", pal.Muted, 6)
	cut, _ := cv.Cuts().At(2, 0)

	DrawUnfolded(cv, &cut, pal)
	assert.Equal(t, "Massive At… ", cv.Plain(), "too wide for the canvas, it starts at its edge and is cut")

	cv = canvas.New(20, 1, pal.Base)
	cv.FitText(2, 0, "Massive Attack", pal.Muted, 6)
	cut, _ = cv.Cuts().At(2, 0)

	DrawUnfolded(cv, &cut, pal)
	assert.Equal(t, "  Massive Attack    ", cv.Plain())
	assert.Equal(t, alt, cv.StyleAt(2, 0).BG)
	assert.Equal(t, alt, cv.StyleAt(16, 0).BG, "a cell after the text")
	assert.Equal(t, pal.Muted.FG, cv.StyleAt(2, 0).FG, "the text keeps its color")
	assert.Equal(t, pal.Base.BG, cv.StyleAt(17, 0).BG)

	cv = canvas.New(16, 1, pal.Base)
	cv.FitText(10, 0, "Massive Attack", pal.Muted, 6)
	cut, _ = cv.Cuts().At(10, 0)

	DrawUnfolded(cv, &cut, pal)
	assert.Equal(t, " Massive Attack ", cv.Plain(), "moved left to end at the edge")
}
