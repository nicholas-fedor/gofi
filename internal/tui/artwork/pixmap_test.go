// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPixmapSize covers the picture taking exactly the size asked for, with at least one pixel
// a side.
func TestPixmapSize(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	bg := opaque(0x1A, 0x1B, 0x26)

	assert.Equal(t, image.Rect(0, 0, 144, 160), Pixmap(img, 144, 160, bg).Bounds())
	assert.Equal(t, image.Rect(0, 0, 1, 1), Pixmap(img, 0, -3, bg).Bounds())
}

// TestPixmapCrop covers a wide cover cropped about its center to a square picture: the bands at
// its sides are left out, so the picture shows only the middle's color.
func TestPixmapCrop(t *testing.T) {
	t.Parallel()

	red, green := opaque(0xFF, 0, 0), opaque(0, 0xFF, 0)
	img := image.NewRGBA(image.Rect(0, 0, 300, 100))

	for y := range 100 {
		for x := range 300 {
			img.SetRGBA(x, y, red)
			if x >= 100 && x < 200 {
				img.SetRGBA(x, y, green)
			}
		}
	}

	pix := Pixmap(img, 50, 50, opaque(0, 0, 0))

	for _, at := range []image.Point{{0, 0}, {25, 25}, {49, 49}} {
		assert.Equal(t, green, pix.RGBAAt(at.X, at.Y), "pixel %v", at)
	}
}

// TestPixmapTransparent covers a transparent cover, which shows the panel's color opaque. It
// also covers an empty cover, which draws the panel's color alone.
func TestPixmapTransparent(t *testing.T) {
	t.Parallel()

	bg := opaque(0x1A, 0x1B, 0x26)
	blank := image.NewRGBA(image.Rect(0, 0, 20, 20))

	pix := Pixmap(blank, 10, 10, bg)
	assert.Equal(t, bg, pix.RGBAAt(5, 5))

	half := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := range 20 {
		for x := range 20 {
			half.SetNRGBA(x, y, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x80})
		}
	}

	mixed := Pixmap(half, 10, 10, opaque(0, 0, 0)).RGBAAt(5, 5)
	assert.InDelta(t, 0x80, int(mixed.R), 2, "half white over black")
	assert.Equal(t, uint8(0xFF), mixed.A)

	empty := Pixmap(image.NewRGBA(image.Rectangle{}), 4, 4, bg)
	assert.Equal(t, bg, empty.RGBAAt(2, 2))
}
