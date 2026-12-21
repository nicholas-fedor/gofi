// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"errors"
	"image"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// FuzzDecodeImage feeds corrupt bytes to the decode path a fetched cover takes and checks that
// nothing panics.
//
// Every input either fails as a cover gofi cannot decode or decodes to an image within the decoding
// limits. That image then shrinks to at most [source.ArtSize] pixels a side.
//
// The seed corpus holds:
//   - the PNG, JPEG, and WebP fixtures, each cut short and with its body flipped.
//   - a GIF.
//   - the bare signature of each format.
//   - a PNG header that claims a huge size.
//
// The fuzzer saves a failing input to testdata/fuzz/FuzzDecodeImage, where it stays as a regression
// seed.
func FuzzDecodeImage(f *testing.F) {
	for _, name := range []string{"cover.png", "cover.jpg", "cover.webp"} {
		data := fixture(f, name)

		f.Add(data)
		f.Add(data[:len(data)/2])

		flipped := append([]byte(nil), data...)
		for i := len(flipped) / 3; i < len(flipped); i += 7 {
			flipped[i] ^= 0xFF
		}

		f.Add(flipped)
	}

	for _, magic := range []string{pngMagic, jpegMagic, gifMagic + "9a", riffMagic + "\x00\x00\x00\x00" + webpMagic} {
		f.Add([]byte(magic))
	}

	f.Add([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x00;"))
	f.Add([]byte(pngMagic + "\x00\x00\x00\x0dIHDR\x7f\xff\xff\xff\x7f\xff\xff\xff\x08\x06\x00\x00\x00"))

	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := decodeImage(data, source.ArtLimit)
		if err != nil {
			if !errors.Is(err, errBadImage) {
				t.Fatalf("decode failed without ErrBadImage: %v", err)
			}

			return
		}

		bounds := img.Bounds()
		if bounds.Empty() || bounds.Dx() > maxSide || bounds.Dy() > maxSide {
			t.Fatalf("decoded an image of %v", bounds)
		}

		small := shrink(img, image.Point{}).Bounds()
		if small.Empty() || small.Dx() > source.ArtSize || small.Dy() > source.ArtSize {
			t.Fatalf("shrank %v to %v", bounds, small)
		}
	})
}
