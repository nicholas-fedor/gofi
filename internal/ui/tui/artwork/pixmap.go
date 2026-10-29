// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// Pixmap returns a cover as a picture of width by height pixels, for a terminal that draws
// pictures at its own resolution. The picture shows the largest part of the cover about its
// center with the picture's shape, scaled to fit. The panel's color shows where the cover is
// transparent.
//
// Parameters:
//   - img: the cover.
//   - width: the picture's width in pixels, at least 1.
//   - height: the picture's height in pixels, at least 1.
//   - bg: the color of the panel behind the picture.
//
// Returns:
//   - *[image.RGBA]: the picture, opaque. An empty cover gives the panel's color alone.
func Pixmap(img image.Image, width, height int, bg color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, max(1, width), max(1, height)))
	panel := color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: math.MaxUint8}

	draw.Draw(out, out.Bounds(), image.NewUniform(panel), image.Point{}, draw.Src)

	src := fit(img.Bounds(), out.Bounds().Dx(), out.Bounds().Dy())
	if !src.Empty() {
		draw.CatmullRom.Scale(out, out.Bounds(), img, src, draw.Over, nil)
	}

	return out
}
