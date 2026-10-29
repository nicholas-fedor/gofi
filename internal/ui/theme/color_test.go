// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseColor covers parseColor reading each kind of theme color, and formatColor writing it
// back as it was given.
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

// TestParseColorErrors covers parseColor rejecting values that are neither "#RRGGBB", an ANSI
// color name nor default. Names in another case are among them.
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

// TestFormatColorOtherTypes covers formatColor writing a color of any other type as its
// "#RRGGBB" value.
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
