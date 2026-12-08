// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"math"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseColor covers reading each kind of theme color, and writing it back as it was given.
func TestParseColor(t *testing.T) {
	t.Parallel()

	// tests lists each theme file value with the color it parses to.
	tests := []struct {
		// want is the parsed color.
		want color.Color
		// value is the color as a theme file gives it.
		value string
	}{
		{value: "#0E1416", want: color.RGBA{R: 0x0E, G: 0x14, B: 0x16, A: 0xFF}},
		{value: "default", want: nil},
		{value: "black", want: ansi.Black},
		{value: "cyan", want: ansi.Cyan},
		{value: "white", want: ansi.White},
		{value: "bright-black", want: ansi.BrightBlack},
		{value: "bright-white", want: ansi.BrightWhite},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()

			got, err := parseColor(tt.value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.value, formatColor(got))
		})
	}
}

// TestParseColorErrors covers rejecting theme colors that are neither "#RRGGBB", an ANSI color
// name nor default. Names in another case are among them.
func TestParseColorErrors(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "Cyan", "bright_black", "bright-orange", "#0E1", "#0E14ZZ", "0E1416"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			got, err := parseColor(value)
			require.ErrorIs(t, err, errBadColor)
			assert.Nil(t, got)
		})
	}
}

// TestFormatColorOtherTypes covers writing a theme color of any other type as its "#RRGGBB"
// value.
func TestFormatColorOtherTypes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "#808080", formatColor(color.Gray{Y: 0x80}))
}

// TestANSIColors covers the theme file names of the ANSI colors: one unique name for each of
// the 16 colors, in palette order.
func TestANSIColors(t *testing.T) {
	t.Parallel()

	named := ansiColors()
	require.Len(t, named, 16)

	seen := map[string]bool{}

	for i, entry := range named {
		assert.Equal(t, i, int(entry.color), entry.name)
		assert.False(t, seen[entry.name], "duplicate %s", entry.name)
		seen[entry.name] = true
	}
}

// TestBuiltinThemesMeetContrastPolicy covers the built-in themes with fixed colors meeting
// each minimum ratio in the design's contrast policy. The Terminal theme is exempt, because the
// terminal sets its colors. TestTerminalPairsStayReadable checks it instead.
func TestBuiltinThemesMeetContrastPolicy(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		if th.ID == terminalID {
			continue
		}

		for _, rule := range policy() {
			fg, bg := fixed(t, th, rule.FG), fixed(t, th, rule.BG)
			ratio := contrast(fg, bg)
			assert.GreaterOrEqual(t, ratio, rule.Min,
				"%s: %s on %s is %.2f:1", th.ID, rule.FG, rule.BG, ratio)
		}

		assert.Empty(t, Unmet(th), th.ID)
	}
}

// TestBuiltinAccentFgOnAccent covers accent-fg on the accent in the built-in themes, as the
// primary buttons and the chosen pills draw it. Each of the 24 themes with fixed colors meets the
// pair, Solarized Dark the closest at 4.56:1. Adjust changes no color of any built-in theme.
func TestBuiltinAccentFgOnAccent(t *testing.T) {
	t.Parallel()

	rule := Rule{FG: AccentFg, BG: Accent, Min: dimMin}
	require.Contains(t, policy(), rule)

	checked, lowest, closest := 0, math.Inf(1), ""

	for _, th := range builtins(t) {
		if th.ID == terminalID {
			continue
		}

		checked++

		ratio := contrast(fixed(t, th, rule.FG), fixed(t, th, rule.BG))
		assert.GreaterOrEqual(t, ratio, rule.Min, "%s: accent-fg on accent is %.2f:1", th.ID, ratio)

		if ratio < lowest {
			lowest, closest = ratio, th.ID
		}

		_, changes := Adjust(th)
		assert.Empty(t, changes, "%s keeps its colors", th.ID)
	}

	assert.Equal(t, 24, checked, "every built-in theme but the Terminal theme")
	assert.Equal(t, "solarized-dark", closest)
	assert.InDelta(t, 4.56, lowest, 0.005)
}

// TestContrast covers Contrast against known WCAG ratios: black on white, its symmetry,
// equal colors and the classic AA gray.
func TestContrast(t *testing.T) {
	t.Parallel()

	black := color.RGBA{A: 0xFF}
	white := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	assert.InDelta(t, 21.0, contrast(black, white), 1e-9)
	assert.InDelta(t, 21.0, contrast(white, black), 1e-9, "order does not matter")
	assert.InDelta(t, 1.0, contrast(white, white), 1e-9)

	gray, err := ParseHex("#767676")
	require.NoError(t, err)
	assert.InDelta(t, 4.54, contrast(gray, white), 0.01, "the classic AA gray")
}

// fixed returns the fixed color of a token in a theme, failing the test when the token takes a
// color of the terminal.
//
// Parameters:
//   - t: the test.
//   - th: the theme.
//   - tok: the token.
//
// Returns:
//   - color.RGBA: the fixed color.
func fixed(t *testing.T, th *Theme, tok Token) color.RGBA {
	t.Helper()

	rgb, ok := th.RGB(tok)
	require.True(t, ok, "%s: %s has a fixed color", th.ID, tok)

	return rgb
}
