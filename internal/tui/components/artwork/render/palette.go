// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package render

import (
	"image/color"
	"math"

	"github.com/charmbracelet/x/ansi"
)

// The xterm 256-color palette has the 16 colors a terminal theme redefines, then a 6x6x6 color
// cube, and then a ramp of 24 grays.
const (
	// cubeFirst is the index of the cube's first color, black.
	cubeFirst = 16
	// cubeSide is how many levels each channel of the cube has.
	cubeSide = 6
	// grayFirst is the index of the ramp's first gray, after the cube.
	grayFirst = cubeFirst + cubeSide*cubeSide*cubeSide
	// grays is how many grays the ramp has.
	grays = 24
	// cubeStep is the step between the cube's levels above the first two.
	cubeStep = 40
	// cubeBase is the level the steps start from, so level 1 is 95.
	cubeBase = 55
	// grayStart is the darkest gray's level.
	grayStart = 8
	// grayStep is the step between the ramp's grays.
	grayStep = 10
)

// The weights of the redmean distance.
const (
	// redmeanBase is the weight of red and of blue before the pair's mean red shifts them.
	redmeanBase = 2
	// redmeanSpan is how far the mean red moves to shift those weights by one.
	redmeanSpan = 256
	// redmeanGreen is the weight of green.
	redmeanGreen = 4
)

// nearest256 returns the color of xterm's palette of 256 colors that is nearest to another color,
// among the color cube and the gray ramp.
//
// It measures by the redmean distance. That distance weighs the channels more like the eye does
// than a plain one. It never returns one of the first 16 colors, because a terminal theme redefines
// those.
//
// Parameters:
//   - want: the color, whose alpha is ignored.
//
// Returns:
//   - [ansi.IndexedColor]: the palette index, from 16 to 255.
func nearest256(want color.RGBA) ansi.IndexedColor {
	best, bestDistance := cubeFirst, math.Inf(1)

	for index := cubeFirst; index < grayFirst+grays; index++ {
		distance := redmean(want, paletteColor(index))
		if distance < bestDistance {
			best, bestDistance = index, distance
		}
	}

	return ansi.IndexedColor(best)
}

// paletteColor returns the color of a palette index from 16 to 255.
//
// Parameters:
//   - index: the palette index.
//
// Returns:
//   - [color.RGBA]: the color.
func paletteColor(index int) color.RGBA {
	if index >= grayFirst {
		level := uint8(grayStart + grayStep*(index-grayFirst)) //nolint:gosec // The level is at most 238.

		return color.RGBA{R: level, G: level, B: level, A: math.MaxUint8}
	}

	cube := index - cubeFirst

	return color.RGBA{
		R: cubeLevel(cube / (cubeSide * cubeSide)),
		G: cubeLevel(cube / cubeSide % cubeSide),
		B: cubeLevel(cube % cubeSide),
		A: math.MaxUint8,
	}
}

// cubeLevel returns the channel value of one of the color cube's six levels, which are 0, 95, 135,
// 175, 215, and 255.
//
// Parameters:
//   - step: the level, from 0 to 5.
//
// Returns:
//   - uint8: the channel value.
func cubeLevel(step int) uint8 {
	if step == 0 {
		return 0
	}

	return uint8(cubeBase + cubeStep*step) //nolint:gosec // The level is at most 255.
}

// redmean returns the squared redmean distance between two colors, in which red weighs more and
// blue less the redder the pair is, and green always weighs most.
//
// Parameters:
//   - a: one color.
//   - b: the other color.
//
// Returns:
//   - float64: the distance, squared, which orders like the distance.
func redmean(a, b color.RGBA) float64 {
	mean := (float64(a.R) + float64(b.R)) / halves
	dr := float64(a.R) - float64(b.R)
	dg := float64(a.G) - float64(b.G)
	db := float64(a.B) - float64(b.B)
	redWeight := redmeanBase + mean/redmeanSpan
	blueWeight := redmeanBase + (math.MaxUint8-mean)/redmeanSpan

	return redWeight*dr*dr + redmeanGreen*dg*dg + blueWeight*db*db
}
