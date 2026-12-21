// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// BenchmarkFrame measures one frame of a 200x50 canvas drawn again, as the TUI draws every frame.
// It is a reset, a row of text on each line in a style of its own, and the render to ANSI text.
func BenchmarkFrame(b *testing.B) {
	base := Style{FG: ansi.BasicColor(7), BG: nil}
	styles := make([]Style, 8)

	for i := range styles {
		styles[i] = Style{FG: color.RGBA{R: uint8(i * 30), G: 120, B: 200, A: 255}, BG: ansi.IndexedColor(i), Bold: i%2 == 0}
	}

	cv := New(200, 50, base)

	b.ReportAllocs()

	for b.Loop() {
		cv.Reset(200, 50, base)

		for row := range 50 {
			cv.Text(2, row, "Kind of Blue · Miles Davis · 1959 · 日本語のタイトル", styles[row%len(styles)], 120)
		}

		_ = cv.Render()
	}
}

// BenchmarkWidth measures the width of plain and wide text, which every layout measures.
func BenchmarkWidth(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		_ = Width("So What · Freddie Freeloader · Blue in Green")
		_ = Width("日本語のタイトル")
	}
}
