// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"testing"
)

// BenchmarkEncodeSixel encodes the Now playing view's 32x16 tile at a 10x20 pixel cell, 320 by
// 318 pixels, as sixel draws it.
func BenchmarkEncodeSixel(b *testing.B) {
	img := picture(320, 318)

	b.ReportAllocs()

	for b.Loop() {
		_, _ = EncodeSixel(img)
	}
}

// BenchmarkUpload encodes the same tile as a kitty graphics upload.
func BenchmarkUpload(b *testing.B) {
	img := picture(320, 320)
	term := Terminal{Tmux: false, Hidden: false}

	b.ReportAllocs()

	for b.Loop() {
		_, _ = Upload(1, img, 32, 16, term)
	}
}
