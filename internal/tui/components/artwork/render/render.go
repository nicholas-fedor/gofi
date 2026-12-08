// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package render

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// Profile is the color depth a terminal draws art in.
type Profile int

// Cell is one terminal cell of a picture: two pixels stacked, drawn as [HalfBlock] with the
// upper pixel as its foreground and the lower pixel as its background.
type Cell struct {
	// Top is the upper pixel's color: a [color.RGBA] in [TrueColor], or an [ansi.IndexedColor]
	// in [ANSI256].
	Top color.Color
	// Bottom is the lower pixel's color, of the same kind as Top.
	Bottom color.Color
}

// tap is one source pixel's share of an output pixel along one axis.
type tap struct {
	// at is the source pixel's offset in its row or column of the cropped image.
	at int
	// weight is how much of the output pixel the source pixel covers, in output pixels.
	weight float64
}

// rgba is a color with each channel from 0 to 255, premultiplied by its alpha.
type rgba [4]float64

// Color profiles.
const (
	// TrueColor draws each pixel in its own 24-bit color.
	TrueColor Profile = iota + 1
	// ANSI256 draws each pixel in the nearest color of the xterm 256-color palette's color cube
	// and gray ramp, leaving out the 16 colors a terminal theme redefines.
	ANSI256
)

// HalfBlock is the glyph every cell of a picture draws: the upper half block.
const HalfBlock = "▀"

// Pixel arithmetic.
const (
	// cellPixels is how many pixels a cell stacks.
	cellPixels = 2
	// halves splits a length in two, to center a crop or average two values.
	halves = 2
	// channelShift turns a 16-bit channel of [color.Color.RGBA] into its 8-bit value.
	channelShift = 8
	// pixelBytes is how many bytes an RGBA pixel takes.
	pixelBytes = 4
)

// Render draws an image into a grid of cells, two pixels to a cell vertically. The grid is cols
// pixels wide and 2*rows pixels tall. The image is cropped about its center to the grid's shape,
// so it is never stretched. Each pixel of the grid takes the area-weighted average of the
// image's pixels it covers. Transparent pixels show the color behind the image.
//
// Parameters:
//   - img: the image. An [*image.RGBA], as the art cache gives, is read in place. Any other
//     image is copied once.
//   - cols: the grid's width in cells.
//   - rows: the grid's height in cells.
//   - profile: the terminal's color depth. Any value other than [ANSI256] draws [TrueColor].
//   - bg: the color behind the image, such as the panel's background, or nil for black.
//
// Returns:
//   - [][]Cell: the grid, row by row, or nil when cols or rows is below 1. An image with no
//     pixels fills the grid with the color behind it.
func Render(img image.Image, cols, rows int, profile Profile, bg color.Color) [][]Cell {
	if cols < 1 || rows < 1 {
		return nil
	}

	back := backdrop(bg)

	crop := fit(img.Bounds(), cols, cellPixels*rows)
	if crop.Empty() {
		blank := paint(flatten(back), profile)

		return grid(cols, rows, func(int, int) Cell { return Cell{Top: blank, Bottom: blank} })
	}

	src := pixels(img, crop)
	xs, ys := spans(crop.Dx(), cols), spans(crop.Dy(), cellPixels*rows)

	return grid(cols, rows, func(col, row int) Cell {
		return Cell{
			Top:    paint(average(src, xs[col], ys[cellPixels*row], back), profile),
			Bottom: paint(average(src, xs[col], ys[cellPixels*row+1], back), profile),
		}
	})
}

// average returns the area-weighted average of the source pixels one output pixel covers,
// over the backdrop.
//
// Parameters:
//   - src: the cropped image's pixels.
//   - columns: the source columns the output pixel covers.
//   - lines: the source rows the output pixel covers.
//   - back: the backdrop's color.
//
// Returns:
//   - [color.RGBA]: the opaque color.
func average(src *image.RGBA, columns, lines []tap, back rgba) color.RGBA {
	var (
		sum          rgba
		width, total float64
	)

	for _, column := range columns {
		width += column.weight
	}

	for _, line := range lines {
		var across rgba

		start := src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+line.at)

		for _, column := range columns {
			at := start + pixelBytes*column.at
			pixel := src.Pix[at : at+pixelBytes : at+pixelBytes]

			across[0] += float64(pixel[0]) * column.weight
			across[1] += float64(pixel[1]) * column.weight
			across[2] += float64(pixel[2]) * column.weight
			across[3] += float64(pixel[3]) * column.weight
		}

		for channel := range sum {
			sum[channel] += across[channel] * line.weight
		}

		total += width * line.weight
	}

	// The backdrop shows through as much as the pixels are transparent.
	through := 1 - sum[3]/total/math.MaxUint8

	return flatten(rgba{
		sum[0]/total + back[0]*through,
		sum[1]/total + back[1]*through,
		sum[2]/total + back[2]*through,
		math.MaxUint8,
	})
}

// backdrop returns the color behind transparent pixels as an opaque color.
//
// Parameters:
//   - bg: the color, or nil for black.
//
// Returns:
//   - rgba: the color, with its alpha at full.
func backdrop(bg color.Color) rgba {
	if bg == nil {
		return rgba{0, 0, 0, math.MaxUint8}
	}

	r, g, b, _ := bg.RGBA()

	return rgba{float64(r >> channelShift), float64(g >> channelShift), float64(b >> channelShift), math.MaxUint8}
}

// fit returns the largest part of an image's bounds, about their center, with the aspect ratio of
// a picture of width by height pixels.
//
// Parameters:
//   - bounds: the image's bounds.
//   - width: the picture's width in pixels, at least 1.
//   - height: the picture's height in pixels, at least 1.
//
// Returns:
//   - [image.Rectangle]: the part of the image to draw, empty for an empty image.
func fit(bounds image.Rectangle, width, height int) image.Rectangle {
	if bounds.Empty() {
		return image.Rectangle{}
	}

	srcW, srcH := bounds.Dx(), bounds.Dy()

	if srcW*height > srcH*width {
		cropW := max(1, srcH*width/height)
		left := bounds.Min.X + (srcW-cropW)/halves

		return image.Rect(left, bounds.Min.Y, left+cropW, bounds.Max.Y)
	}

	cropH := max(1, srcW*height/width)
	top := bounds.Min.Y + (srcH-cropH)/halves

	return image.Rect(bounds.Min.X, top, bounds.Max.X, top+cropH)
}

// flatten returns an opaque color with 8-bit channels.
//
// Parameters:
//   - c: the color, whose alpha is ignored.
//
// Returns:
//   - [color.RGBA]: the color, opaque.
func flatten(c rgba) color.RGBA {
	return color.RGBA{R: to8(c[0]), G: to8(c[1]), B: to8(c[2]), A: math.MaxUint8}
}

// grid builds a grid of cells row by row.
//
// Parameters:
//   - cols: the grid's width in cells, at least 1.
//   - rows: the grid's height in cells, at least 1.
//   - cell: returns the cell at a column and row.
//
// Returns:
//   - [][]Cell: the grid, each row its own slice.
func grid(cols, rows int, cell func(col, row int) Cell) [][]Cell {
	out := make([][]Cell, 0, rows)

	for row := range rows {
		line := make([]Cell, 0, cols)

		for col := range cols {
			line = append(line, cell(col, row))
		}

		out = append(out, line)
	}

	return out
}

// paint returns a color as the profile draws it.
//
// Parameters:
//   - pixel: the opaque color.
//   - profile: the terminal's color depth.
//
// Returns:
//   - [color.Color]: pixel in [TrueColor]. In [ANSI256], the nearest color of the xterm palette
//     past its first 16, which a terminal theme redefines.
func paint(pixel color.RGBA, profile Profile) color.Color {
	switch profile {
	case ANSI256:
		return nearest256(pixel)
	case TrueColor:
		return pixel
	default:
		return pixel
	}
}

// pixels returns the part of an image to draw as premultiplied RGBA pixels. An RGBA image is
// read in place. Any other image is copied, which premultiplies its colors.
//
// Parameters:
//   - img: the image.
//   - crop: the part to draw, inside the image's bounds.
//
// Returns:
//   - *[image.RGBA]: the pixels, whose bounds are crop.
func pixels(img image.Image, crop image.Rectangle) *image.RGBA {
	if src, ok := img.(*image.RGBA); ok {
		sub, isRGBA := src.SubImage(crop).(*image.RGBA)
		if isRGBA {
			return sub
		}
	}

	out := image.NewRGBA(crop)
	draw.Draw(out, crop, img, crop.Min, draw.Src)

	return out
}

// spans returns the source pixels each output pixel along one axis covers, and how much of the
// output pixel each covers. An output pixel smaller than a source pixel covers one or two of
// them in part, so it always takes a sample.
//
// Parameters:
//   - length: how many source pixels there are, at least 1.
//   - count: how many output pixels there are, at least 1.
//
// Returns:
//   - [][]tap: the source pixels of each output pixel, in order, by their offset from the first.
func spans(length, count int) [][]tap {
	out := make([][]tap, 0, count)
	scale := float64(length) / float64(count)

	for i := range count {
		low, high := float64(i)*scale, float64(i+1)*scale

		var covered []tap

		for at := int(low); at < length && float64(at) < high; at++ {
			weight := min(high, float64(at+1)) - max(low, float64(at))
			if weight > 0 {
				covered = append(covered, tap{at: at, weight: weight})
			}
		}

		out = append(out, covered)
	}

	return out
}

// to8 rounds a channel to an 8-bit value.
//
// Parameters:
//   - value: the channel, from 0 to 255.
//
// Returns:
//   - uint8: the 8-bit channel, clamped.
func to8(value float64) uint8 {
	return uint8(math.Round(min(max(value, 0), math.MaxUint8)))
}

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

	switch {
	case src.Empty():
		// The panel's color shows alone.
	case src.Size() == out.Bounds().Size():
		// A cover kept at the picture's size is copied, with nothing to scale.
		draw.Draw(out, out.Bounds(), img, src.Min, draw.Over)
	default:
		draw.CatmullRom.Scale(out, out.Bounds(), img, src, draw.Over, nil)
	}

	return out
}
