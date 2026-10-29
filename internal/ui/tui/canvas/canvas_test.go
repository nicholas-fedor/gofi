// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// TestTextAndClipping covers Text cutting writes at the canvas edge and at maxWidth. It also
// covers Text ignoring rows outside the canvas and returning the number of columns written.
func TestTextAndClipping(t *testing.T) {
	t.Parallel()

	c := New(8, 2, Style{})
	assert.Equal(t, 5, c.Text(1, 0, "hello", Style{}, -1))
	assert.Equal(t, 3, c.Text(5, 1, "worlds", Style{}, -1), "cut at the canvas edge")
	assert.Equal(t, 2, c.Text(0, 1, "abc", Style{}, 2), "cut at maxWidth")
	assert.Zero(t, c.Text(0, 5, "x", Style{}, -1), "rows outside are ignored")

	assert.Equal(t, " hello  \nab   wor", c.Plain())
}

// TestWideGraphemes covers double-width characters:
//   - a wide character that only half fits becomes a space.
//   - overwriting either half clears the whole character.
//   - combining marks join their base.
func TestWideGraphemes(t *testing.T) {
	t.Parallel()

	c := New(6, 1, Style{})
	assert.Equal(t, 6, c.Text(0, 0, "夜に駆", Style{}, -1))
	assert.Equal(t, "夜に駆", c.Plain())

	c = New(5, 1, Style{})
	assert.Equal(t, 5, c.Text(0, 0, "夜に駆", Style{}, -1), "a half-fitting wide char is a space")
	assert.Equal(t, "夜に ", c.Plain())

	c = New(4, 1, Style{})
	c.Text(0, 0, "夜に", Style{}, -1)
	c.Text(1, 0, "x", Style{}, -1)
	assert.Equal(t, " xに", c.Plain(), "overwriting half of a wide char clears it")

	c = New(4, 1, Style{})
	c.Text(0, 0, "夜に", Style{}, -1)
	c.Text(2, 0, "y", Style{}, -1)
	assert.Equal(t, "夜y ", c.Plain())

	c = New(3, 1, Style{})
	assert.Equal(t, 3, c.Text(0, 0, "éab", Style{}, -1), "combining marks join their base")
	assert.Equal(t, "éab", c.Plain())
}

// TestNegativeX covers text that starts left of the canvas, which is clipped to the part
// that falls inside.
func TestNegativeX(t *testing.T) {
	t.Parallel()

	c := New(4, 1, Style{})
	c.Text(-2, 0, "abcdef", Style{}, -1)
	assert.Equal(t, "cdef", c.Plain())
}

// TestFill covers Fill blanking a rectangle and clipping it to the canvas. The wide chars it cuts
// at either edge become spaces.
func TestFill(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}

	c := New(4, 2, Style{})
	c.Text(0, 0, "abcd", Style{}, -1)
	c.Fill(1, 0, 2, 5, Style{BG: red})
	assert.Equal(t, "a  d\n    ", c.Plain())

	c.Fill(-3, 0, 2, 1, Style{BG: red})
	c.Fill(5, 0, 2, 1, Style{BG: red})
	assert.Equal(t, "a  d\n    ", c.Plain(), "a rectangle outside the canvas fills nothing")

	wide := New(6, 1, Style{})
	wide.Text(0, 0, "夜に駆", Style{}, -1)
	wide.Fill(1, 0, 2, 1, Style{BG: red})
	assert.Equal(t, "    駆", wide.Plain(), "the wide chars cut at both edges become spaces")
}

// TestRenderEmitsStyleChanges covers Render emitting one SGR sequence per run of equal
// style. It also covers 24-bit foregrounds, the italic and underline attributes and a trailing
// reset.
func TestRenderEmitsStyleChanges(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}
	blue := color.RGBA{B: 0xFF, A: 0xFF}

	c := New(4, 1, Style{BG: blue})
	c.Text(0, 0, "ab", Style{FG: red, Bold: true}, -1)

	out := c.Render()
	assert.Equal(t, "ab  ", ansi.Strip(out))
	assert.Equal(t, 2, strings.Count(out, "\x1b[0;"), "one style for ab and one for the spaces")
	assert.Contains(t, out, "38;2;255;0;0", "truecolor foreground")
	assert.True(t, strings.HasSuffix(out, ansi.ResetStyle))

	styled := New(1, 1, Style{Italic: true, Underline: true})
	assert.Contains(t, styled.Render(), ";3;4m")
}

// TestRenderColors covers the SGR sequence Render starts a cell with for each kind of color:
//   - the basic codes for the 16 ANSI colors.
//   - 39 and 49 for the terminal's default foreground and background.
//   - the 256-color codes for a color of the xterm palette, such as cover art draws in a
//     terminal of 256 colors.
//   - the 24-bit codes only for other colors.
func TestRenderColors(t *testing.T) {
	t.Parallel()

	// tests lists each style with the sequence that starts its cell.
	tests := []struct {
		// name names the case.
		name string
		// want is the escape sequence.
		want string
		// style is the cell style.
		style Style
	}{
		{name: "defaults", style: Style{}, want: "\x1b[0;39;49m"},
		{name: "basic foreground", style: Style{FG: ansi.Cyan}, want: "\x1b[0;36;49m"},
		{name: "black foreground", style: Style{FG: ansi.Black}, want: "\x1b[0;30;49m"},
		{name: "bright foreground", style: Style{FG: ansi.BrightBlack}, want: "\x1b[0;90;49m"},
		{name: "basic background", style: Style{BG: ansi.Cyan}, want: "\x1b[0;39;46m"},
		{
			name: "bright pair", style: Style{FG: ansi.BrightWhite, BG: ansi.BrightBlack, Bold: true},
			want: "\x1b[0;97;100;1m",
		},
		{
			name: "256 colors", style: Style{FG: ansi.IndexedColor(196), BG: ansi.IndexedColor(21)},
			want: "\x1b[0;38;5;196;48;5;21m",
		},
		{
			name: "truecolor", style: Style{FG: color.RGBA{R: 0xFF, A: 0xFF}, BG: color.RGBA{B: 0xFF, A: 0xFF}},
			want: "\x1b[0;38;2;255;0;0;48;2;0;0;255m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := New(1, 1, tt.style).Render()
			assert.Equal(t, tt.want+" "+ansi.ResetStyle, out)
		})
	}
}

// TestFitAndWidth covers Fit truncating with an ellipsis and Width counting display columns.
// It also covers the canvas dimensions, with negative sizes clamped to zero.
func TestFitAndWidth(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Massi…", Fit("Massive Attack", 6))
	assert.Equal(t, "Air", Fit("Air", 6))
	assert.Empty(t, Fit("Air", 0))
	assert.Equal(t, 4, Width("夜に"))
	assert.Equal(t, 8, New(8, 3, Style{}).Width())
	assert.Equal(t, 3, New(8, 3, Style{}).Height())
	assert.Equal(t, 0, New(-1, -1, Style{}).Width())
}

// TestFitTail covers FitTail keeping the end of text that is too wide behind an ellipsis. Text
// that fits is kept whole.
func TestFitTail(t *testing.T) {
	t.Parallel()

	// tests lists each text and width with the text FitTail keeps.
	tests := []struct {
		// name names the case.
		name string
		// text is the text to fit.
		text string
		// want is the fitted text.
		want string
		// width is how many cells the text may take.
		width int
	}{
		{name: "fits", text: "boards", want: "boards", width: 6},
		{name: "cut", text: "boards of canada", want: "…canada", width: 7},
		{name: "wide graphemes", text: "夜に駆ける", want: "…ける", width: 5},
		{name: "no room", text: "boards", want: "", width: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := FitTail(tt.text, tt.width)

			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, Width(got), tt.width)
		})
	}
}

// TestReset covers a canvas drawn again. It takes its new size and style and keeps no text, zone
// or picture of the frame before. It reuses its cells when they are enough.
func TestReset(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}

	c := New(4, 2, Style{})
	c.Text(0, 0, "abcd", Style{}, -1)
	c.Mark(0, 0, 1, 1, "zone")

	first := &c.cells[0]

	c.Reset(3, 2, Style{BG: red})
	assert.Equal(t, "   \n   ", c.Plain())
	assert.Equal(t, 3, c.Width())
	assert.Empty(t, c.Zones())
	assert.Same(t, first, &c.cells[0], "a smaller frame reuses the cells")
	assert.Contains(t, c.Render(), "48;2;255;0;0")

	c.Reset(10, 10, Style{})
	assert.Equal(t, 10, c.Height())
}

// TestRenderCachesStyles covers the escape sequences a canvas renders being kept by style.
func TestRenderCachesStyles(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}

	c := New(2, 1, Style{FG: red})
	first := c.Render()
	assert.Equal(t, first, c.Render())
	assert.Len(t, c.sgrs, 1)
}

// TestTextClusters covers three kinds of text:
//   - ASCII text, written a byte a cell.
//   - an ASCII letter that a combining mark follows, which stays one cell with its mark.
//   - text that is not UTF-8.
func TestTextClusters(t *testing.T) {
	t.Parallel()

	c := New(5, 1, Style{})
	assert.Equal(t, 4, c.Text(0, 0, "café", Style{}, -1))
	assert.Equal(t, "café ", c.Plain())
	assert.Equal(t, 4, Width("café"))
	assert.Equal(t, 5, Width("plain"))
	assert.Equal(t, 2, Width("夜"))

	c = New(5, 1, Style{})
	c.Text(0, 0, "caf\xe9", Style{}, -1)
	assert.Equal(t, "caf\ufffd ", c.Plain(), "a byte that is not UTF-8 shows as U+FFFD")
}
