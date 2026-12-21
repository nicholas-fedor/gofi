// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi/sixel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncodeSixel covers a picture as a sixel image. It is a DCS sequence that keeps the cells
// behind unset pixels, and whose payload decodes to the picture's size and colors.
func TestEncodeSixel(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 12, 18))
	red, blue := color.RGBA{R: 0xFF, A: 0xFF}, color.RGBA{B: 0xFF, A: 0xFF}

	for y := range 18 {
		for x := range 12 {
			img.SetRGBA(x, y, red)
			if x >= 6 {
				img.SetRGBA(x, y, blue)
			}
		}
	}

	seq, err := EncodeSixel(img)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(seq, "\x1bP0;1q"), "%.20q", seq)
	require.True(t, strings.HasSuffix(seq, "\x1b\\"))

	payload := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1bP0;1q"), "\x1b\\")

	got, err := new(sixel.Decoder).Decode(strings.NewReader(payload))
	require.NoError(t, err)
	assert.Equal(t, image.Rect(0, 0, 12, 18), got.Bounds())

	r, _, b, _ := got.At(2, 9).RGBA()
	assert.Greater(t, r, b, "red on the left")

	r, _, b, _ = got.At(9, 9).RGBA()
	assert.Greater(t, b, r, "blue on the right")
}

// TestPaint covers drawing sixel images at their cells:
//   - the cursor is saved first and put back last.
//   - each image follows a move to its top left cell, counted from 1.
//   - no image draws nothing.
func TestPaint(t *testing.T) {
	t.Parallel()

	places := []Place{{Image: "<a>", Col: 0, Row: 2}, {Image: "<b>", Col: 26, Row: 3}}

	assert.Equal(t, "\x1b7\x1b[3;1H<a>\x1b[4;27H<b>\x1b8", Paint(places))
	assert.Empty(t, Paint(nil))
}
