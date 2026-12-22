// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package icon

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The colors the tests draw with.
var (
	// testInk is the icon's color.
	testInk = color.RGBA{R: 0xe0, G: 0x6c, B: 0x75, A: 0xff}
	// testBg is the color around it.
	testBg = color.RGBA{R: 0x1e, G: 0x1e, B: 0x2e, A: 0xff}
)

// testSide is the side of the square pictures the tests draw, in pixels. The icon fills 200 pixels
// of it from pixel 20, so one unit of an outline is 200/24 pixels.
const testSide = 240

// TestDraw covers each icon drawn where its outline puts it:
//   - the repeat loop's bar is ink, and its middle is not.
//   - repeat one's 1 fills that middle.
//   - the shuffle arrows cross in the middle.
//   - the margin around each icon stays the background.
func TestDraw(t *testing.T) {
	t.Parallel()

	// tests lists an icon with points of its outline, in outline units, and whether each is ink.
	tests := []struct {
		name  string
		shape Shape
		ink   map[[2]float32]bool
	}{
		{name: "repeat", shape: Repeat, ink: map[[2]float32]bool{{10, 6}: true, {12.5, 12}: false, {12, 18}: true}},
		{name: "repeat one", shape: RepeatOne, ink: map[[2]float32]bool{{10, 6}: true, {12.5, 12}: true}},
		{name: "shuffle", shape: Shuffle, ink: map[[2]float32]bool{{12, 12}: true, {2, 22}: false, {22, 2}: false}},
		{name: "star", shape: Star, ink: map[[2]float32]bool{{12, 12}: true, {12, 4}: true, {12, 20}: false}},
		{name: "star outline", shape: StarOutline, ink: map[[2]float32]bool{{12, 12}: false, {12, 4}: true, {3, 9.5}: true}},
		{
			name: "note", shape: Note,
			ink: map[[2]float32]bool{{12.6, 6}: true, {15.5, 9}: true, {10, 17.7}: true, {15.5, 16}: false, {8, 8}: false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			picture := Draw(tt.shape, testSide, testSide, testInk, testBg)
			assert.Equal(t, image.Rect(0, 0, testSide, testSide), picture.Bounds())

			for at, ink := range tt.ink {
				want := testBg
				if ink {
					want = testInk
				}

				assert.Equal(t, want, pixel(picture, at), "at %v", at)
			}

			assert.Equal(t, testBg, picture.RGBAAt(5, 5), "the margin")
			assert.Equal(t, testBg, picture.RGBAAt(testSide-5, testSide-5), "the margin")
		})
	}
}

// TestDrawWide covers a picture wider than it is high, two cells of a terminal side by side, where
// the icon takes the height and is drawn in the middle, with the background at its sides.
func TestDrawWide(t *testing.T) {
	t.Parallel()

	picture := Draw(Repeat, 2*testSide, testSide, testInk, testBg)

	for row := range testSide {
		assert.Equal(t, testBg, picture.RGBAAt(testSide/2-1, row), "row %d left of the shape", row)
		assert.Equal(t, testBg, picture.RGBAAt(testSide*3/2+1, row), "row %d right of the shape", row)
	}

	assert.Equal(t, testInk, picture.RGBAAt(testSide/2+20+int(10*200/24), 20+int(6*200/24)))
}

// TestDrawNothing covers an icon with no outline and a picture with no pixels, which draw the
// background alone.
func TestDrawNothing(t *testing.T) {
	t.Parallel()

	picture := Draw(Shape(9), 24, 24, testInk, testBg)
	assert.Equal(t, testBg, picture.RGBAAt(12, 12))

	assert.Equal(t, image.Rect(0, 0, 0, 0), Draw(Repeat, 0, 0, testInk, testBg).Bounds())
}

// pixel returns the color of a test picture at a point of an outline.
//
// Parameters:
//   - picture: a picture of 240 pixels a side.
//   - at: the point, in outline units.
//
// Returns:
//   - color.RGBA: the pixel's color.
func pixel(picture *image.RGBA, at [2]float32) color.RGBA {
	const margin, side = 20, 200

	return picture.RGBAAt(margin+int(at[0]*side/viewBox), margin+int(at[1]*side/viewBox))
}
