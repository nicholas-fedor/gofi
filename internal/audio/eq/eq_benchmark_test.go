// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package eq

import "testing"

// BenchmarkApply measures filtering one chunk of 1,024 frames through all ten bands, which is the
// most work a curve gives the audio thread.
func BenchmarkApply(b *testing.B) {
	curve := Curve{Gains: [Bands]float64{6, 5, 4, 2, -1, -1, 2, 4, 5, 6}, Preamp: -2}
	frames := sine(1000, rate)[:1024]

	var f Filter

	b.ReportAllocs()

	for b.Loop() {
		f.Apply(frames, &curve, rate)
	}
}
