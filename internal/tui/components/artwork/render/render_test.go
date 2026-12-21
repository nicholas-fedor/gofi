// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package render

import (
	"image"
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// opaque returns an opaque color.
//
// Parameters:
//   - r: the red channel.
//   - g: the green channel.
//   - b: the blue channel.
//
// Returns:
//   - color.RGBA: the color.
func opaque(r, g, b uint8) color.RGBA {
	return color.RGBA{R: r, G: g, B: b, A: 0xFF}
}

// gradient returns a 4x4 image whose red channel rises by 64 a column and whose green channel rises
// by 64 a row. Both go from 0 to 192 from the image's origin. Each pixel is set through img.Set, so
// any image type can hold it.
//
// Parameters:
//   - img: the 4x4 image to paint.
//
// Returns:
//   - image.Image: the same image, painted.
func gradient(img interface {
	image.Image
	Set(x, y int, c color.Color)
},
) image.Image {
	origin := img.Bounds().Min

	for y := range 4 {
		for x := range 4 {
			img.Set(origin.X+x, origin.Y+y, opaque(uint8(x*64), uint8(y*64), 0))
		}
	}

	return img
}

// TestRenderGradient covers area-weighted averaging on a known gradient, where each of the four
// pixels of a 2x1 grid averages a 2x2 block of the image, whatever the image's type.
func TestRenderGradient(t *testing.T) {
	t.Parallel()

	square := image.Rect(0, 0, 4, 4)

	offset, ok := image.NewRGBA(image.Rect(0, 0, 6, 6)).SubImage(square.Add(image.Pt(1, 2))).(*image.RGBA)
	require.True(t, ok)

	want := [][]Cell{{
		{Top: opaque(32, 32, 0), Bottom: opaque(32, 160, 0)},
		{Top: opaque(160, 32, 0), Bottom: opaque(160, 160, 0)},
	}}

	// tests lists the gradient as each image type.
	tests := []struct {
		// img is the gradient.
		img image.Image
		// name names the image type.
		name string
	}{
		{name: "RGBA", img: gradient(image.NewRGBA(square))},
		{name: "NRGBA", img: gradient(image.NewNRGBA(square))},
		{name: "RGBA64", img: gradient(image.NewRGBA64(square))},
		{name: "offset origin", img: gradient(offset)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, Render(tt.img, 2, 1, TrueColor, nil))
		})
	}
}

// TestRenderOnePixelPerCell covers a grid as large as the image, whose every pixel passes through
// unchanged, the even rows on top and the odd rows below.
func TestRenderOnePixelPerCell(t *testing.T) {
	t.Parallel()

	grid := Render(gradient(image.NewRGBA(image.Rect(0, 0, 4, 4))), 4, 2, TrueColor, nil)
	require.Len(t, grid, 2)

	for row := range 2 {
		require.Len(t, grid[row], 4)
		assert.Equal(t, 4, cap(grid[row]), "a row cannot grow into the next")

		for col := range 4 {
			assert.Equal(t, opaque(uint8(col*64), uint8(row*128), 0), grid[row][col].Top)
			assert.Equal(t, opaque(uint8(col*64), uint8(row*128+64), 0), grid[row][col].Bottom)
		}
	}
}

// TestRenderCropsToShape covers an image of another aspect ratio than the grid, whose center is
// drawn and whose sides are cut. An image smaller than the grid fills it with its own pixels.
func TestRenderCropsToShape(t *testing.T) {
	t.Parallel()

	wide := image.NewRGBA(image.Rect(0, 0, 3, 1))
	wide.Set(0, 0, color.Black)
	wide.Set(1, 0, color.White)
	wide.Set(2, 0, color.Black)

	white := opaque(0xFF, 0xFF, 0xFF)
	assert.Equal(t, [][]Cell{{{Top: white, Bottom: white}}}, Render(wide, 1, 1, TrueColor, nil))
}

// TestRenderTransparency covers transparent pixels, which show the backdrop:
//   - a clear pixel is the backdrop.
//   - a half clear white pixel is gray over black.
//   - no backdrop is black.
func TestRenderTransparency(t *testing.T) {
	t.Parallel()

	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0, B: 0, A: 0})
	img.SetNRGBA(0, 1, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 128})

	grid := Render(img, 1, 1, TrueColor, opaque(10, 20, 30))
	assert.Equal(t, opaque(10, 20, 30), grid[0][0].Top)
	assert.Equal(t, opaque(133, 138, 143), grid[0][0].Bottom)

	grid = Render(img, 1, 1, TrueColor, nil)
	assert.Equal(t, opaque(0, 0, 0), grid[0][0].Top)
	assert.Equal(t, opaque(128, 128, 128), grid[0][0].Bottom)
}

// TestRenderProfiles covers the colors each profile draws. Truecolor and a profile that is not set
// draw 24-bit colors. The palette profile draws indexes into the 256 colors.
func TestRenderProfiles(t *testing.T) {
	t.Parallel()

	img := gradient(image.NewRGBA(image.Rect(0, 0, 4, 4)))

	for _, profile := range []Profile{TrueColor, Profile(0)} {
		cell := Render(img, 1, 1, profile, nil)[0][0]
		assert.IsType(t, color.RGBA{}, cell.Top)
		assert.IsType(t, color.RGBA{}, cell.Bottom)
	}

	grid := Render(img, 4, 2, ANSI256, nil)
	assert.Equal(t, ansi.IndexedColor(16), grid[0][0].Top, "black")
	assert.Equal(t, nearest256(opaque(192, 192, 0)), grid[1][3].Bottom)
}

// TestRenderEmpty covers a grid without cells, which is nil. It also covers an image without
// pixels, which fills the grid with the backdrop.
func TestRenderEmpty(t *testing.T) {
	t.Parallel()

	img := gradient(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	assert.Nil(t, Render(img, 0, 1, TrueColor, nil))
	assert.Nil(t, Render(img, 1, -1, TrueColor, nil))

	back := opaque(1, 2, 3)
	blank := Render(image.NewRGBA(image.Rectangle{}), 2, 1, TrueColor, back)
	assert.Equal(t, [][]Cell{{{Top: back, Bottom: back}, {Top: back, Bottom: back}}}, blank)

	blank = Render(image.NewRGBA(image.Rectangle{}), 1, 1, ANSI256, back)
	assert.Equal(t, ansi.IndexedColor(16), blank[0][0].Top)
}

// TestSpans covers the source pixels each output pixel covers:
//   - whole pixels.
//   - pixels shared between two output pixels.
//   - a source pixel larger than the output pixels, which each output pixel still samples.
func TestSpans(t *testing.T) {
	t.Parallel()

	assert.Equal(t, [][]tap{{{at: 0, weight: 1}, {at: 1, weight: 1}}, {{at: 2, weight: 1}, {at: 3, weight: 1}}},
		spans(4, 2))
	assert.Equal(t, [][]tap{{{at: 0, weight: 1}, {at: 1, weight: 0.5}}, {{at: 1, weight: 0.5}, {at: 2, weight: 1}}},
		spans(3, 2))
	assert.Equal(t, [][]tap{{{at: 0, weight: 0.5}}, {{at: 0, weight: 0.5}}}, spans(1, 2))
}

// TestRenderSharedPixels covers output pixels that share a source pixel, which counts for half of
// each.
func TestRenderSharedPixels(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 3, 3))

	for y := range 3 {
		img.SetRGBA(0, y, opaque(0, 0, 0))
		img.SetRGBA(1, y, opaque(90, 90, 90))
		img.SetRGBA(2, y, opaque(180, 180, 180))
	}

	grid := Render(img, 2, 1, TrueColor, nil)
	assert.Equal(t, opaque(30, 30, 30), grid[0][0].Top, "(0 + 90/2) / 1.5")
	assert.Equal(t, opaque(150, 150, 150), grid[0][1].Bottom, "(90/2 + 180) / 1.5")
}

// TestFit covers cropping an image to a picture's shape:
//   - the sides of a wide image.
//   - the top and bottom of a tall one.
//   - a matching image whole.
//   - a sliver kept at one pixel.
//   - an empty image.
func TestFit(t *testing.T) {
	t.Parallel()

	// tests lists each image and picture shape and the part drawn.
	tests := []struct {
		// name names the case.
		name string
		// bounds is the image's rectangle.
		bounds image.Rectangle
		// want is the part drawn.
		want image.Rectangle
		// width and height are the picture's shape.
		width, height int
	}{
		{name: "wide", bounds: image.Rect(0, 0, 320, 240), width: 8, height: 8, want: image.Rect(40, 0, 280, 240)},
		{name: "tall", bounds: image.Rect(0, 0, 240, 320), width: 8, height: 8, want: image.Rect(0, 40, 240, 280)},
		{name: "matching", bounds: image.Rect(5, 5, 105, 55), width: 20, height: 10, want: image.Rect(5, 5, 105, 55)},
		{name: "sliver", bounds: image.Rect(0, 0, 10, 1), width: 1, height: 10, want: image.Rect(4, 0, 5, 1)},
		{name: "empty", bounds: image.Rectangle{}, width: 8, height: 8, want: image.Rectangle{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, fit(tt.bounds, tt.width, tt.height))
		})
	}
}

// TestTo8 covers rounding channels to 8 bits and clamping values outside the range.
func TestTo8(t *testing.T) {
	t.Parallel()

	assert.Equal(t, uint8(0), to8(-5))
	assert.Equal(t, uint8(128), to8(128))
	assert.Equal(t, uint8(128), to8(127.5))
	assert.Equal(t, uint8(127), to8(127.4))
	assert.Equal(t, uint8(255), to8(300))
}

// TestPixmapSize covers the picture taking exactly the size asked for, with at least one pixel a
// side.
func TestPixmapSize(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	bg := opaque(0x1A, 0x1B, 0x26)

	assert.Equal(t, image.Rect(0, 0, 144, 160), Pixmap(img, 144, 160, bg).Bounds())
	assert.Equal(t, image.Rect(0, 0, 1, 1), Pixmap(img, 0, -3, bg).Bounds())
}

// TestPixmapSameSize covers a cover whose shorter side is the picture's.
//
// The picture shows its pixels as they are, cropped about the center, with none scaled. A cover of
// the picture's own size is such a cover. It holds for a square cover, a wide one, a tall one, and
// a picture that is not square.
func TestPixmapSameSize(t *testing.T) {
	t.Parallel()

	// tests lists each cover's size and the picture's size.
	tests := []struct {
		// cover is the cover's size.
		cover image.Point
		// picture is the picture's size.
		picture image.Point
	}{
		{cover: image.Pt(160, 160), picture: image.Pt(160, 160)},
		{cover: image.Pt(200, 160), picture: image.Pt(160, 160)},
		{cover: image.Pt(160, 200), picture: image.Pt(160, 160)},
		{cover: image.Pt(160, 160), picture: image.Pt(144, 160)},
	}

	for _, tt := range tests {
		t.Run(tt.cover.String()+" in "+tt.picture.String(), func(t *testing.T) {
			t.Parallel()

			img := image.NewRGBA(image.Rectangle{Min: image.Point{}, Max: tt.cover})
			state := uint32(1)

			for i := range img.Pix {
				// A linear congruential generator, whose upper bits vary most.
				state = state*1664525 + 1013904223

				img.Pix[i] = uint8(state >> 24)

				if i%4 == 3 {
					img.Pix[i] = 0xFF
				}
			}

			pix := Pixmap(img, tt.picture.X, tt.picture.Y, opaque(0, 0, 0))
			left, top := (tt.cover.X-tt.picture.X)/2, (tt.cover.Y-tt.picture.Y)/2

			for y := range tt.picture.Y {
				for x := range tt.picture.X {
					require.Equal(t, img.RGBAAt(x+left, y+top), pix.RGBAAt(x, y), "pixel %d, %d", x, y)
				}
			}
		})
	}
}

// TestPixmapCrop covers a wide cover cropped about its center to a square picture. The bands at
// its sides are left out, and the picture shows only the middle's color.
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

// TestPixmapTransparent covers a transparent cover, which shows the panel's color opaque. It also
// covers an empty cover, which draws the panel's color alone.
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
