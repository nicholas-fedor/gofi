// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package icon

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/vector"
)

// Shape is one of the icons.
type Shape int

// The icons.
const (
	// Shuffle is two crossing arrows.
	Shuffle Shape = iota + 1
	// Repeat is a loop of two arrows.
	Repeat
	// RepeatOne is the loop with a 1 inside.
	RepeatOne
	// Star is a filled star, for what is a favorite.
	Star
	// StarOutline is the outline of a star, for what is no favorite.
	StarOutline
	// Note is an eighth note, for what has no cover art.
	Note
)

// Icon geometry, from the Material Design outlines and the design's boards.
const (
	// viewBox is the side of the square the outlines are drawn in.
	viewBox = 24
	// inner is the side of the part of the box the icon fills, inside a margin.
	inner = 20
	// halves splits the room left around the icon between its two sides.
	halves = 2
)

// outlines are the outlines of the icons, as SVG path data in a 24 by 24 box. The note is the
// design's own, and the others are Material Design's.
var outlines = map[Shape]string{
	Shuffle: "M10.59 9.17L5.41 4 4 5.41l5.17 5.17 1.42-1.41zM14.5 4l2.04 2.04L4 18.59 5.41 20 17.96 7.46 " +
		"20 9.5V4h-5.5zm.33 9.41l-1.41 1.41 3.13 3.13L14.5 20H20v-5.5l-2.04 2.04-3.13-3.13z",
	Repeat:    "M7 7h10v3l4-4-4-4v3H5v6h2V7zm10 10H7v-3l-4 4 4 4v-3h12v-6h-2v4z",
	RepeatOne: "M7 7h10v3l4-4-4-4v3H5v6h2V7zm10 10H7v-3l-4 4 4 4v-3h12v-6h-2v4zm-4-2V9h-1l-2 1v1h1.5v4H13z",
	Star:      "M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z",
	StarOutline: "M22 9.24l-7.19-.62L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21 12 17.27 18.18 21l-1.63-7.03L22 " +
		"9.24zM12 15.4l-3.76 2.27 1-4.28-3.32-2.88 4.38-.38L12 6.1l1.71 4.04 4.38.38-3.32 2.88 1 4.28L12 15.4z",
	Note: "M12 3.6h1.2C13.5 6.9 18.3 8.1 16.8 14.1 16.8 10.8 15 9.9 13.2 9.3v8.1H12z" +
		"M13.1 16.41C13.6 17.64 12.57 19.21 10.8 19.93 9.03 20.64 7.2 20.22 6.7 18.99 6.2 17.76 7.23 16.19 9 15.47 " +
		"10.77 14.76 12.6 15.18 13.1 16.41z",
}

// Draw paints an icon in one color on another, in the middle of a picture of width by height
// pixels. The icon is as large as fits with a margin around it.
//
// Parameters:
//   - shape: the icon.
//   - width: the picture's width in pixels.
//   - height: the picture's height in pixels.
//   - ink: the icon's color.
//   - bg: the color around it.
//
// Returns:
//   - *[image.RGBA]: the picture, or a picture of the background color alone for an icon with no
//     outline.
func Draw(shape Shape, width, height int, ink, bg color.Color) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	contours, err := parse(outlines[shape])
	if err != nil || len(contours) == 0 || width <= 0 || height <= 0 {
		return picture
	}

	side := float32(min(width, height)) * inner / viewBox
	scale := side / viewBox
	left := (float32(width) - side) / halves
	top := (float32(height) - side) / halves

	raster := vector.NewRasterizer(width, height)

	for _, contour := range contours {
		raster.MoveTo(left+contour[0].x*scale, top+contour[0].y*scale)

		for _, at := range contour[1:] {
			raster.LineTo(left+at.x*scale, top+at.y*scale)
		}

		raster.ClosePath()
	}

	raster.Draw(picture, picture.Bounds(), image.NewUniform(ink), image.Point{})

	return picture
}
