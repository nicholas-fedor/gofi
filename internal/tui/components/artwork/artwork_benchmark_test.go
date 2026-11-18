// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"image/color"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
)

// BenchmarkRender draws a 20x10 tile, 20x20 pixels, in each profile. It draws from a 600x600
// cover, the largest the art cache keeps.
func BenchmarkRender(b *testing.B) {
	const side = 600

	cover := image.NewRGBA(image.Rect(0, 0, side, side))

	for y := range side {
		for x := range side {
			cover.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 255 / side), G: uint8(y * 255 / side), B: uint8((x + y) * 255 / (2 * side)), A: 0xFF,
			})
		}
	}

	for _, profile := range []struct {
		// name names the profile.
		name string
		// profile is the profile.
		profile render.Profile
	}{
		{name: "truecolor", profile: render.TrueColor},
		{name: "256 colors", profile: render.ANSI256},
	} {
		b.Run(profile.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = render.Render(cover, 20, 10, profile.profile, nil)
			}
		})
	}
}

// BenchmarkPixmap draws the Now playing view's 32x16 tile at a 10x20 pixel cell, 320x320
// pixels, as kitty graphics and sixel upload it. It draws from a 600x600 cover, the largest the
// art cache keeps.
func BenchmarkPixmap(b *testing.B) {
	const side = 600

	cover := image.NewRGBA(image.Rect(0, 0, side, side))

	for y := range side {
		for x := range side {
			cover.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 255 / side), G: uint8(y * 255 / side), B: uint8((x + y) * 255 / (2 * side)), A: 0xFF,
			})
		}
	}

	bg := color.RGBA{R: 0x1A, G: 0x1B, B: 0x26, A: 0xFF}

	b.ReportAllocs()

	for b.Loop() {
		_ = render.Pixmap(cover, 320, 320, bg)
	}
}
