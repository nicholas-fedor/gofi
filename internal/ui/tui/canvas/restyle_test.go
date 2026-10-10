// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRestyle covers Restyle changing the style of every cell, wide ones included, while the
// text stays as it was.
func TestRestyle(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	gray := color.RGBA{R: 128, G: 128, B: 128, A: 255}

	c := New(5, 2, Style{FG: red})
	c.Text(0, 1, "夜a", Style{FG: red, Bold: true}, -1)

	c.Restyle(func(style Style) Style {
		style.FG = gray

		return style
	})

	assert.Equal(t, "     \n夜a  ", c.Plain())

	for row := range 2 {
		for col := range 5 {
			assert.Equal(t, gray, c.StyleAt(col, row).FG, "cell %d,%d", col, row)
		}
	}

	assert.True(t, c.StyleAt(2, 1).Bold, "the rest of the style stays")
}

// TestStyleAt covers StyleAt returning a cell's style, and the zero style outside the canvas.
func TestStyleAt(t *testing.T) {
	t.Parallel()

	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}

	c := New(3, 2, Style{})
	c.Text(1, 1, "x", Style{BG: blue, Underline: true}, -1)

	assert.Equal(t, Style{BG: blue, Underline: true}, c.StyleAt(1, 1))
	assert.Equal(t, Style{}, c.StyleAt(0, 0))

	// outside lists cells off each edge of the canvas.
	outside := [][2]int{{-1, 0}, {3, 0}, {0, -1}, {0, 2}}
	for _, at := range outside {
		assert.Equal(t, Style{}, c.StyleAt(at[0], at[1]), "cell %v", at)
	}
}
