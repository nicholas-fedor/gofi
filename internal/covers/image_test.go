// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

// The offsets of a PNG file's IHDR chunk, which holds the image's size.
const (
	// ihdrType is where the chunk's type starts, after the signature and the chunk's length.
	ihdrType = 12
	// ihdrWidth is where the width starts, after the type.
	ihdrWidth = 16
	// ihdrEnd is where the chunk's data ends and its checksum starts.
	ihdrEnd = 29
)

// encodePNG encodes a small image in one color as a PNG.
//
// Parameters:
//   - t: the test.
//   - width: the width.
//   - height: the height.
//
// Returns:
//   - []byte: the PNG.
func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}

	var buf bytes.Buffer

	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

// resizedPNG returns a 1x1 PNG whose header claims another size, with a valid checksum.
//
// Parameters:
//   - t: the test.
//   - width: the claimed width.
//   - height: the claimed height.
//
// Returns:
//   - []byte: the PNG.
func resizedPNG(t *testing.T, width, height uint32) []byte {
	t.Helper()

	data := encodePNG(t, 1, 1)

	binary.BigEndian.PutUint32(data[ihdrWidth:], width)
	binary.BigEndian.PutUint32(data[ihdrWidth+4:], height)
	binary.BigEndian.PutUint32(data[ihdrEnd:], crc32.ChecksumIEEE(data[ihdrType:ihdrEnd]))

	return data
}

// encodeGIF encodes a small paletted image as a GIF.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the GIF.
func encodeGIF(t *testing.T) []byte {
	t.Helper()

	img := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.Black, color.White})

	var buf bytes.Buffer

	require.NoError(t, gif.Encode(&buf, img, nil))

	return buf.Bytes()
}

// TestDecodeImage covers decoding each format by its leading bytes, and refusing:
//   - bytes of no known format.
//   - a broken header.
//   - a header that claims a size too large to decode.
//   - a broken body.
//   - an image over the byte limit.
func TestDecodeImage(t *testing.T) {
	t.Parallel()

	cover := fixture(t, "cover.png")

	// tests lists each image and the size it decodes to, or none for a failure.
	tests := []struct {
		// name names the case.
		name string
		// data is the encoded image.
		data []byte
		// want is the decoded size, or the zero point for a failure.
		want image.Point
		// limit is the byte limit.
		limit int
	}{
		{name: "PNG", data: cover, want: image.Pt(800, 600), limit: len(cover)},
		{name: "JPEG", data: fixture(t, "cover.jpg"), want: image.Pt(64, 48), limit: 1 << 20},
		{name: "WebP", data: fixture(t, "cover.webp"), want: image.Pt(16, 16), limit: 1 << 20},
		{name: "GIF", data: encodeGIF(t), want: image.Pt(3, 2), limit: 1 << 20},
		{name: "unknown", data: []byte("<html>"), want: image.Point{}, limit: 1 << 20},
		{name: "empty", data: nil, want: image.Point{}, limit: 1 << 20},
		{name: "short RIFF", data: []byte("RIFF"), want: image.Point{}, limit: 1 << 20},
		{name: "broken header", data: []byte(pngMagic + "IHDR"), want: image.Point{}, limit: 1 << 20},
		{name: "too wide", data: resizedPNG(t, maxSide+1, 1), want: image.Point{}, limit: 1 << 20},
		{name: "too many pixels", data: resizedPNG(t, maxSide, maxSide), want: image.Point{}, limit: 1 << 20},
		{name: "broken body", data: resizedPNG(t, 2, 2), want: image.Point{}, limit: 1 << 20},
		{name: "over the limit", data: cover, want: image.Point{}, limit: len(cover) - 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			img, err := decodeImage(tt.data, tt.limit)

			if tt.want == (image.Point{}) {
				require.ErrorIs(t, err, errBadImage)
				assert.Nil(t, img)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, size(img))
		})
	}
}

// TestDecodable covers the pixel limits each color model has. An image with 8 bits a channel has
// the whole limit, one with 16 bits a channel has half, and a CMYK one has a quarter.
func TestDecodable(t *testing.T) {
	t.Parallel()

	side := 4096 // 16M pixels, half the 32M limit for 8 bits a channel.

	for model, want := range map[color.Model]bool{
		color.RGBAModel:    true,
		color.YCbCrModel:   true,
		color.NRGBA64Model: true,
		color.CMYKModel:    false,
	} {
		assert.Equal(t, want, decodable(image.Config{ColorModel: model, Width: side, Height: side}), "%T", model)
	}

	over := image.Config{ColorModel: color.Gray16Model, Width: side, Height: side + 1}
	assert.False(t, decodable(over), "16 bits a channel over half the limit")
}

// TestSafely covers a decoder that panics, which fails as a cover gofi cannot decode.
//
// It also covers one that does not, whose result passes through.
func TestSafely(t *testing.T) {
	t.Parallel()

	img, err := safely("PNG", func() (image.Image, error) { panic("index out of range") })
	require.ErrorIs(t, err, errBadImage)
	assert.Contains(t, err.Error(), "index out of range")
	assert.Nil(t, img)

	want := image.NewGray(image.Rect(0, 0, 1, 1))

	img, err = safely("PNG", func() (image.Image, error) { return want, nil })
	require.NoError(t, err)
	assert.Same(t, want, img)
}

// TestShrink covers:
//   - scaling down by the longer side with the aspect ratio kept.
//   - a side that would round to nothing kept at one pixel.
//   - images that fit kept at their size.
//   - an image whose origin is not at 0, 0.
func TestShrink(t *testing.T) {
	t.Parallel()

	// tests lists each image's bounds and the size it shrinks to.
	tests := []struct {
		// bounds is the image's rectangle.
		bounds image.Rectangle
		// want is the shrunk size.
		want image.Point
	}{
		{bounds: image.Rect(0, 0, 800, 600), want: image.Pt(600, 450)},
		{bounds: image.Rect(0, 0, 600, 800), want: image.Pt(450, 600)},
		{bounds: image.Rect(0, 0, 2000, 2), want: image.Pt(600, 1)},
		{bounds: image.Rect(0, 0, 600, 600), want: image.Pt(600, 600)},
		{bounds: image.Rect(0, 0, 64, 48), want: image.Pt(64, 48)},
		{bounds: image.Rect(10, 20, 74, 68), want: image.Pt(64, 48)},
	}

	for _, tt := range tests {
		t.Run(tt.bounds.String(), func(t *testing.T) {
			t.Parallel()

			src := image.NewRGBA(tt.bounds)
			src.Set(tt.bounds.Min.X, tt.bounds.Min.Y, color.White)

			out := shrink(src, image.Point{})
			assert.Equal(t, image.Rectangle{Min: image.Point{}, Max: tt.want}, out.Bounds())

			if tt.want == tt.bounds.Size() {
				assert.Equal(t, color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, out.RGBAAt(0, 0),
					"a copy keeps its pixels")
			}
		})
	}
}

// TestShrinkForPicture covers a cover kept for a picture of another aspect ratio. The part at the
// cover's center fills the picture at the picture's size, and the cover's two ends are left out.
func TestShrinkForPicture(t *testing.T) {
	t.Parallel()

	red, blue := color.RGBA{R: 0xFF, G: 0, B: 0, A: 0xFF}, color.RGBA{R: 0, G: 0, B: 0xFF, A: 0xFF}

	// The cover is red but for a blue square at its center, which is the part a square picture
	// keeps.
	wide := image.NewRGBA(image.Rect(10, 20, 1010, 820))
	draw.Draw(wide, wide.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(wide, image.Rect(110, 20, 910, 820), image.NewUniform(blue), image.Point{}, draw.Src)

	out := shrink(wide, image.Pt(160, 160))
	require.Equal(t, image.Rect(0, 0, 160, 160), out.Bounds())

	for _, at := range []image.Point{{X: 0, Y: 0}, {X: 159, Y: 0}, {X: 0, Y: 159}, {X: 159, Y: 159}, {X: 80, Y: 80}} {
		assert.Equal(t, blue, out.RGBAAt(at.X, at.Y), "pixel %v", at)
	}

	small := image.NewRGBA(image.Rect(0, 0, 120, 100))
	draw.Draw(small, small.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(small, image.Rect(10, 0, 110, 100), image.NewUniform(blue), image.Point{}, draw.Src)

	out = shrink(small, image.Pt(160, 160))
	require.Equal(t, image.Rect(0, 0, 100, 100), out.Bounds(), "a cover with fewer pixels is never scaled up")
	assert.Equal(t, blue, out.RGBAAt(0, 0))
	assert.Equal(t, blue, out.RGBAAt(99, 99))
}

// TestFramed covers the part of a cover that is kept and the size it is kept at:
//   - the whole cover has its longer side at 600 pixels, or its own size when it is smaller.
//   - a cover for a picture keeps the part at its center with the picture's shape, at the picture's
//     size.
//   - a cover with fewer pixels than its picture keeps that part as it is.
//   - a side keeps at least one pixel.
func TestFramed(t *testing.T) {
	t.Parallel()

	// tests lists each cover's size, the picture it is kept for, the part kept, and its size.
	tests := []struct {
		// name names the case.
		name string
		// cover is the cover's size.
		cover image.Point
		// picture is the picture's size, or the zero point for the whole cover.
		picture image.Point
		// part is the part of the cover that is kept.
		part image.Rectangle
		// want is the size kept.
		want image.Point
	}{
		{name: "whole", cover: image.Pt(3000, 2000), picture: image.Point{}, part: image.Rect(0, 0, 3000, 2000), want: image.Pt(600, 400)},
		{name: "whole and small", cover: image.Pt(300, 200), picture: image.Point{}, part: image.Rect(0, 0, 300, 200), want: image.Pt(300, 200)},
		{name: "whole and thin", cover: image.Pt(8000, 2), picture: image.Point{}, part: image.Rect(0, 0, 8000, 2), want: image.Pt(600, 1)},
		{name: "square", cover: image.Pt(1425, 1425), picture: image.Pt(160, 160), part: image.Rect(0, 0, 1425, 1425), want: image.Pt(160, 160)},
		{name: "wide", cover: image.Pt(1000, 800), picture: image.Pt(160, 160), part: image.Rect(100, 0, 900, 800), want: image.Pt(160, 160)},
		{name: "tall", cover: image.Pt(800, 1000), picture: image.Pt(160, 160), part: image.Rect(0, 100, 800, 900), want: image.Pt(160, 160)},
		{name: "square for a tall picture", cover: image.Pt(1520, 1520), picture: image.Pt(144, 152), part: image.Rect(40, 0, 1480, 1520), want: image.Pt(144, 152)},
		{name: "smaller than the picture", cover: image.Pt(120, 100), picture: image.Pt(160, 160), part: image.Rect(10, 0, 110, 100), want: image.Pt(100, 100)},
		{name: "thin", cover: image.Pt(8000, 2), picture: image.Pt(160, 160), part: image.Rect(3999, 0, 4001, 2), want: image.Pt(2, 2)},
		{name: "one pixel tall for a wide picture", cover: image.Pt(1, 9), picture: image.Pt(160, 16), part: image.Rect(0, 4, 1, 5), want: image.Pt(1, 1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			part, kept := framed(image.Rectangle{Min: image.Point{}, Max: tt.cover}, tt.picture)
			assert.Equal(t, tt.part, part)
			assert.Equal(t, tt.want, kept)
		})
	}
}

// TestShrinkMatchesFilter covers the pixels of an image shrunk in strips.
//
// They are those the Catmull-Rom filter gives in one pass over the whole image, within the rounding
// to 8 bits between the two sides. The images hold noise, which no filter flatters, at sizes whose
// strips end unevenly and that are wide, tall, a few pixels thin, and away from the origin.
//
// The noise keeps away from black and white, where the filter overshoots and the 8 bits between the
// sides clip it.
func TestShrinkMatchesFilter(t *testing.T) {
	t.Parallel()

	// tests lists the bounds of each image.
	tests := []image.Rectangle{
		image.Rect(0, 0, 1425, 1425),
		image.Rect(0, 0, 2000, 700),
		image.Rect(0, 0, 700, 1900),
		image.Rect(10, 20, 1310, 1020),
		image.Rect(0, 0, 2000, 10),
		image.Rect(0, 0, 10, 2000),
	}

	for _, bounds := range tests {
		t.Run(bounds.String(), func(t *testing.T) {
			t.Parallel()

			src := noise(bounds)
			out := shrink(src, image.Point{})

			want := image.NewRGBA(out.Bounds())
			draw.CatmullRom.Scale(want, want.Bounds(), src, bounds, draw.Src, nil)

			worst := 0

			for i := range want.Pix {
				worst = max(worst, int(want.Pix[i])-int(out.Pix[i]), int(out.Pix[i])-int(want.Pix[i]))
			}

			assert.LessOrEqual(t, worst, 2, "the largest difference of any channel")
		})
	}
}

// TestShrinkMemory covers the memory a cover of 3,000 pixels a side holds at once while it shrinks.
//
// That is under 32 MiB beside the cover itself, where the filter's buffer for the whole image alone
// is 58 MiB. The test sets the collector for the whole process and reads its heap, so it runs apart
// from the parallel tests.
func TestShrinkMemory(t *testing.T) {
	const (
		// side is the cover's width and height.
		side = 3000
		// most is the most the heap may grow by.
		most = 32 << 20
	)

	src := image.NewGray(image.Rect(0, 0, side, side))

	// A collection at every tenth of growth keeps garbage from counting as memory held.
	defer debug.SetGCPercent(debug.SetGCPercent(10))

	runtime.GC()

	var before runtime.MemStats

	runtime.ReadMemStats(&before)

	done, highest := make(chan struct{}), make(chan uint64, 1)

	go func() {
		var (
			stats runtime.MemStats
			seen  uint64
		)

		for {
			runtime.ReadMemStats(&stats)

			seen = max(seen, stats.HeapAlloc)

			select {
			case <-done:
				highest <- seen

				return
			case <-time.After(time.Millisecond):
			}
		}
	}()

	out := shrink(src, image.Point{})

	close(done)

	peak := <-highest

	assert.Equal(t, image.Rect(0, 0, 600, 600), out.Bounds())
	assert.Greater(t, peak, before.HeapAlloc, "the heap was read while the cover shrank")
	assert.Less(t, peak-before.HeapAlloc, uint64(most))
}

// noise returns an image of pixels that each differ from their neighbors. Every run gives the same
// one, with each channel between 48 and 207.
//
// Parameters:
//   - bounds: the image's rectangle.
//
// Returns:
//   - *[image.RGBA]: the image, which is opaque.
func noise(bounds image.Rectangle) *image.RGBA {
	img := image.NewRGBA(bounds)
	state := uint32(1)

	for i := range img.Pix {
		// A linear congruential generator, whose upper bits vary most.
		state = state*1664525 + 1013904223

		img.Pix[i] = 48 + uint8(state>>24)%160

		if i%4 == 3 {
			img.Pix[i] = 0xFF
		}
	}

	return img
}
