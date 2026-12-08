// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// codec decodes one image format.
type codec struct {
	// config reads an image's size from its header.
	config func(r io.Reader) (image.Config, error)
	// decode decodes the whole image.
	decode func(r io.Reader) (image.Image, error)
	// name names the format, for errors.
	name string
}

// Decoding limits, which keep a crafted image from taking the memory of a huge one.
const (
	// maxSide is the widest and tallest image decoded.
	maxSide = 8192
	// maxPixels is the most pixels a decoded image may have, in a model of 8 bits a channel.
	maxPixels = 32 << 20
	// maxWidePixels is the most pixels an image in a model of 16 bits a channel may have.
	maxWidePixels = maxPixels / 2
	// maxCMYKPixels is the most pixels a CMYK image may have.
	maxCMYKPixels = maxPixels / 4
)

// halves splits what a cover has too much of along one side between its two ends.
const halves = 2

// The leading bytes that name each image format.
const (
	// pngMagic starts every PNG file.
	pngMagic = "\x89PNG\r\n\x1a\n"
	// jpegMagic starts every JPEG file.
	jpegMagic = "\xff\xd8\xff"
	// gifMagic starts every GIF file, of either version.
	gifMagic = "GIF8"
	// riffMagic starts every WebP file, before its size.
	riffMagic = "RIFF"
	// webpMagic follows the size in a WebP file.
	webpMagic = "WEBP"
	// webpAt is the byte offset where "WEBP" starts, after the RIFF tag and the size.
	webpAt = 8
)

// decodeImage decodes a cover by its leading bytes, whatever media type its source gave. It
// reads the image's size from its header first and refuses an image too large to decode, before
// corrupt or crafted bytes take much memory. A decoder that panics on them is a failure too.
//
// Parameters:
//   - data: the encoded image.
//   - limit: the largest the encoded image may be, in bytes.
//
// Returns:
//   - [image.Image]: the image, with at least one pixel.
//   - error: the failure of a cover gofi cannot decode.
func decodeImage(data []byte, limit int) (image.Image, error) {
	if len(data) > limit {
		return nil, fmt.Errorf("%w: over %d bytes", errBadImage, limit)
	}

	format, ok := sniff(data)
	if !ok {
		return nil, fmt.Errorf("%w: unknown format", errBadImage)
	}

	return safely(format.name, func() (image.Image, error) { return format.read(data) })
}

// pixelsOf returns how many pixels an encoded image's header says it holds.
//
// Parameters:
//   - data: the encoded image.
//
// Returns:
//   - int: the pixels, or 0 for bytes that are no image gofi decodes.
func pixelsOf(data []byte) int {
	format, ok := sniff(data)
	if !ok {
		return 0
	}

	cfg, err := format.config(bytes.NewReader(data))
	if err != nil || !decodable(cfg) {
		return 0
	}

	return cfg.Width * cfg.Height
}

// read decodes an image of the codec's format, once its header shows a size it may decode.
//
// Parameters:
//   - data: the encoded image.
//
// Returns:
//   - [image.Image]: the image, with at least one pixel.
//   - error: the failure of a cover gofi cannot decode.
func (f codec) read(data []byte) (image.Image, error) {
	cfg, err := f.config(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %s header: %w", errBadImage, f.name, err)
	}

	if !decodable(cfg) {
		return nil, fmt.Errorf("%w: %s of %dx%d", errBadImage, f.name, cfg.Width, cfg.Height)
	}

	img, err := f.decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errBadImage, f.name, err)
	}

	if img.Bounds().Empty() {
		return nil, fmt.Errorf("%w: empty %s", errBadImage, f.name)
	}

	return img, nil
}

// decodable reports whether an image's header shows a size gofi decodes. That is at least one
// pixel and at most 8192 pixels a side. It is also at most 33,554,432 pixels, or half that in a
// model of 16 bits a channel and a quarter of it in CMYK.
//
// Parameters:
//   - cfg: the image's header.
//
// Returns:
//   - bool: whether the image may be decoded.
func decodable(cfg image.Config) bool {
	width, height := cfg.Width, cfg.Height

	return width >= 1 && height >= 1 && width <= maxSide && height <= maxSide &&
		width*height <= pixelLimit(cfg.ColorModel)
}

// pixelLimit returns the most pixels an image of a color model may have. An image in a model
// that takes more memory a pixel may have fewer. A CMYK JPEG keeps four components in full. A
// model of 16 bits a channel takes twice the memory of one of 8.
//
// Parameters:
//   - model: the image's color model.
//
// Returns:
//   - int: the most pixels.
func pixelLimit(model color.Model) int {
	switch model {
	case color.CMYKModel:
		return maxCMYKPixels
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		return maxWidePixels
	default:
		return maxPixels
	}
}

// safely runs a decode and turns a panic in it into a failure.
//
// Parameters:
//   - name: the format's name, for errors.
//   - decode: the decode.
//
// Returns:
//   - [image.Image]: the decoded image.
//   - error: the failure of the decode, or the failure of a cover gofi cannot decode when it
//     panicked.
func safely(name string, decode func() (image.Image, error)) (image.Image, error) {
	var (
		img image.Image
		err error
	)

	func() {
		defer func() {
			if r := recover(); r != nil {
				img, err = nil, fmt.Errorf("%w: %s decoder failed: %v", errBadImage, name, r)
			}
		}()

		img, err = decode()
	}()

	if err != nil {
		return nil, err
	}

	return img, nil
}

// framed returns the part of a cover that is kept and the size it is kept at. The whole cover is
// kept with its longer side at most [source.ArtSize] pixels. A cover kept for a picture keeps the
// part at its center that has the picture's shape, at the picture's size. A cover is never scaled
// up, so one with fewer pixels than its picture keeps that part as it is. Each side keeps at
// least one pixel.
//
// Parameters:
//   - bounds: the cover's rectangle.
//   - size: the picture in pixels, or the zero point for the whole cover.
//
// Returns:
//   - [image.Rectangle]: the part of the cover that is kept.
//   - [image.Point]: the size it is kept at.
func framed(bounds image.Rectangle, size image.Point) (image.Rectangle, image.Point) {
	width, height := bounds.Dx(), bounds.Dy()

	if size == (image.Point{}) {
		if longer := max(width, height); longer > source.ArtSize {
			width, height = max(1, width*source.ArtSize/longer), max(1, height*source.ArtSize/longer)
		}

		return bounds, image.Pt(width, height)
	}

	part := bounds

	if width*size.Y > height*size.X {
		wide := max(1, height*size.X/size.Y)

		part.Min.X += (width - wide) / halves

		part.Max.X = part.Min.X + wide
	} else {
		tall := max(1, width*size.Y/size.X)

		part.Min.Y += (height - tall) / halves

		part.Max.Y = part.Min.Y + tall
	}

	if part.Dx() < size.X || part.Dy() < size.Y {
		return part, part.Size()
	}

	return part, size
}

// shrink scales an image down to the size a cover is kept at, with the Catmull-Rom filter. The
// whole cover keeps its aspect ratio. A cover kept for a picture keeps the part at its center
// that fills the picture. A part that fits keeps its size. Either way the result is a copy in
// RGBA.
//
// The filter keeps 32 bytes for each pixel of a buffer as wide as its result and as tall as its
// source, which is 58 MiB for a cover of 3,000 pixels a side. To use a smaller buffer, shrink
// scales the width first, a strip of 64 rows at a time, and then the height, a strip of 16 columns
// at a time. A strip scaled along one side alone takes nothing from its neighbors, and the buffer
// is the size of one strip. The image between the two sides has 8 bits a channel, so a result can
// differ by a few levels from one pass over the whole image, most where the filter overshoots
// black or white.
//
// Parameters:
//   - img: the image.
//   - size: the picture the cover is kept for, in pixels, or the zero point for the whole cover.
//
// Returns:
//   - *[image.RGBA]: the scaled copy, with its origin at 0, 0.
func shrink(img image.Image, size image.Point) *image.RGBA {
	const (
		// rows is how many rows the width is scaled for at a time.
		rows = 64
		// columns is how many columns the height is scaled for at a time.
		columns = 16
	)

	part, kept := framed(img.Bounds(), size)
	out := image.NewRGBA(image.Rectangle{Min: image.Point{}, Max: kept})

	if kept == part.Size() {
		draw.Draw(out, out.Bounds(), img, part.Min, draw.Src)

		return out
	}

	narrow := image.NewRGBA(image.Rect(0, 0, kept.X, part.Dy()))
	byRows := draw.CatmullRom.NewScaler(kept.X, rows, part.Dx(), rows)

	for top := 0; top < part.Dy(); top += rows {
		bottom := min(top+rows, part.Dy())

		byRows.Scale(narrow, image.Rect(0, top, kept.X, bottom), img,
			image.Rect(part.Min.X, part.Min.Y+top, part.Max.X, part.Min.Y+bottom), draw.Src, nil)
	}

	byColumns := draw.CatmullRom.NewScaler(columns, kept.Y, columns, part.Dy())

	for left := 0; left < kept.X; left += columns {
		right := min(left+columns, kept.X)

		byColumns.Scale(out, image.Rect(left, 0, right, kept.Y), narrow, image.Rect(left, 0, right, part.Dy()),
			draw.Src, nil)
	}

	return out
}

// sniff finds an image's format by its leading bytes.
//
// Parameters:
//   - data: the encoded image.
//
// Returns:
//   - codec: the format's decoder.
//   - bool: whether the bytes start like a PNG, JPEG, GIF or WebP file.
func sniff(data []byte) (codec, bool) {
	switch {
	case bytes.HasPrefix(data, []byte(pngMagic)):
		return codec{config: png.DecodeConfig, decode: png.Decode, name: "PNG"}, true
	case bytes.HasPrefix(data, []byte(jpegMagic)):
		return codec{config: jpeg.DecodeConfig, decode: jpeg.Decode, name: "JPEG"}, true
	case bytes.HasPrefix(data, []byte(gifMagic)):
		return codec{config: gif.DecodeConfig, decode: gif.Decode, name: "GIF"}, true
	case bytes.HasPrefix(data, []byte(riffMagic)) && bytes.HasPrefix(data[min(webpAt, len(data)):], []byte(webpMagic)):
		return codec{config: webp.DecodeConfig, decode: webp.Decode, name: "WebP"}, true
	default:
		return codec{config: nil, decode: nil, name: ""}, false
	}
}
