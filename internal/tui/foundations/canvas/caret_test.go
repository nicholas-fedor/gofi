// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestPlaceCaret covers where a canvas has its caret, which is on the cell last placed. It has none
// outside the canvas.
//
// Drawing over the cell, restyling the whole canvas, a reset, or a drop takes it away. Drawing
// beside the cell, or restyling an area such as the row under the pointer, keeps it.
func TestPlaceCaret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		after func(cv *Canvas)
		name  string
		want  bool
	}{
		{name: "placed", after: func(*Canvas) {}, want: true},
		{name: "text beside it", after: func(cv *Canvas) { cv.Text(0, 1, "ab", Style{}, -1) }, want: true},
		{name: "text over it", after: func(cv *Canvas) { cv.Text(0, 1, "abcd", Style{}, -1) }, want: false},
		{name: "fill over it", after: func(cv *Canvas) { cv.Fill(2, 0, 3, 2, Style{}) }, want: false},
		{name: "fill beside it", after: func(cv *Canvas) { cv.Fill(3, 0, 3, 3, Style{}) }, want: true},
		{name: "restyled", after: func(cv *Canvas) { cv.Restyle(func(s Style) Style { return s }) }, want: false},
		{
			name: "area restyled",
			after: func(cv *Canvas) {
				cv.RestyleArea(layout.Rect{Col: 0, Row: 1, Width: 6, Height: 1}, func(s Style) Style { return s })
			},
			want: true,
		},
		{name: "reset", after: func(cv *Canvas) { cv.Reset(6, 3, Style{}) }, want: false},
		{name: "dropped", after: func(cv *Canvas) { cv.DropCaret() }, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := New(6, 3, Style{})
			cv.PlaceCaret(0, 0)
			cv.PlaceCaret(2, 1)
			tt.after(cv)

			caret, ok := cv.Caret()
			assert.Equal(t, tt.want, ok)

			if tt.want {
				assert.Equal(t, Caret{Col: 2, Row: 1}, caret, "the last caret placed counts")
			}
		})
	}

	cv := New(6, 3, Style{})
	cv.PlaceCaret(6, 0)
	cv.PlaceCaret(0, -1)

	_, ok := cv.Caret()
	assert.False(t, ok, "a cell outside the canvas places no caret")
}

// TestPasteCaret covers a caret on a canvas copied onto another, which moves with the cells it lies
// in, and is left out when they are. A paste over the canvas's own caret takes it.
func TestPasteCaret(t *testing.T) {
	t.Parallel()

	src := New(6, 4, Style{})
	src.PlaceCaret(2, 1)

	dst := New(10, 6, Style{})
	dst.PlaceCaret(4, 2)
	dst.Paste(src, 3, 1, 4)

	caret, ok := dst.Caret()
	assert.True(t, ok)
	assert.Equal(t, Caret{Col: 5, Row: 2}, caret, "the caret moves with the copied columns")

	dst = New(10, 6, Style{})
	dst.PlaceCaret(4, 2)
	dst.Paste(src, 3, 1, 2)

	_, ok = dst.Caret()
	assert.False(t, ok, "a caret right of the copied columns is not copied, and the paste covers the canvas's own")

	dst = New(6, 4, Style{})
	dst.PasteRows(src, []int{0, 1, 3}, 0, 6, 1)

	caret, ok = dst.Caret()
	assert.True(t, ok)
	assert.Equal(t, Caret{Col: 2, Row: 2}, caret, "the caret lands with its row")

	dst = New(6, 4, Style{})
	dst.PasteRows(src, []int{0, 2}, 0, 6, 0)

	_, ok = dst.Caret()
	assert.False(t, ok, "a caret on a row left out is not copied")
}
