// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// TestNearest256 covers mapping colors to the palette:
//   - the cube's corners and colors.
//   - the gray ramp's ends and middle, which win over the cube's grays.
//   - colors between palette entries, such as the brand cyan.
func TestNearest256(t *testing.T) {
	t.Parallel()

	// tests lists each color and the palette index it maps to.
	tests := []struct {
		// name names the color.
		name string
		// in is the color.
		in color.RGBA
		// want is the palette index.
		want ansi.IndexedColor
	}{
		{name: "black", in: opaque(0, 0, 0), want: 16},
		{name: "white", in: opaque(255, 255, 255), want: 231},
		{name: "red", in: opaque(255, 0, 0), want: 196},
		{name: "green", in: opaque(0, 255, 0), want: 46},
		{name: "blue", in: opaque(0, 0, 255), want: 21},
		{name: "cube steel blue", in: opaque(0x5F, 0x87, 0xAF), want: 67},
		{name: "darkest gray", in: opaque(8, 8, 8), want: 232},
		{name: "middle gray", in: opaque(128, 128, 128), want: 244},
		{name: "lightest gray", in: opaque(238, 238, 238), want: 255},
		{name: "near middle gray", in: opaque(127, 127, 127), want: 244},
		{name: "near black", in: opaque(1, 1, 1), want: 16},
		{name: "near red", in: opaque(250, 4, 2), want: 196},
		{name: "brand cyan", in: opaque(0x61, 0xE0, 0xEE), want: 81},
		{name: "brand sand", in: opaque(0xD6, 0xC2, 0x95), want: 180},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Nearest256(tt.in))
		})
	}
}

// TestNearest256Nearest covers a sweep of colors: none maps to the 16 colors a theme
// redefines, and none maps to an entry farther than the classic choice of the nearest cube level
// in each channel or the nearest gray of the channels' mean.
func TestNearest256Nearest(t *testing.T) {
	t.Parallel()

	for r := 0; r < 256; r += 15 {
		for g := 0; g < 256; g += 15 {
			for b := 0; b < 256; b += 15 {
				in := opaque(uint8(r), uint8(g), uint8(b))
				got := Nearest256(in)

				assert.GreaterOrEqual(t, int(got), cubeFirst, "%+v", in)

				mean := (r + g + b) / 3
				gray := grayFirst + min(max((mean-grayStart+grayStep/2)/grayStep, 0), grays-1)
				classic := cubeFirst + 36*nearestLevel(r) + 6*nearestLevel(g) + nearestLevel(b)

				distance := redmean(in, paletteColor(int(got)))
				assert.LessOrEqual(t, distance, redmean(in, paletteColor(classic)), "%+v", in)
				assert.LessOrEqual(t, distance, redmean(in, paletteColor(gray)), "%+v", in)
			}
		}
	}
}

// TestPaletteColor covers the palette's colors from 16 on, which match the xterm palette the
// terminal library draws.
func TestPaletteColor(t *testing.T) {
	t.Parallel()

	for index := cubeFirst; index < grayFirst+grays; index++ {
		r, g, b, _ := ansi.IndexedColor(index).RGBA()
		want := opaque(uint8(r>>8), uint8(g>>8), uint8(b>>8))

		assert.Equal(t, want, paletteColor(index), "%+v", index)
	}
}

// nearestLevel returns the cube level nearest to a channel value, as xterm picks it.
//
// Parameters:
//   - value: the channel value.
//
// Returns:
//   - int: the level, from 0 to 5.
func nearestLevel(value int) int {
	switch {
	case value < 48:
		return 0
	case value < 115:
		return 1
	default:
		return (value - 35) / 40
	}
}
