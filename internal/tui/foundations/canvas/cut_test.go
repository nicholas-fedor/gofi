// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestFitText covers a text drawn to fit: one that fits is drawn whole and records no cut, and one
// it cuts short records its whole text, its cells, and its style.
//
// A cut drawn later lies over one drawn before it, and Reset forgets the cuts.
func TestFitText(t *testing.T) {
	t.Parallel()

	red := Style{FG: color.RGBA{R: 0xFF, A: 0xFF}}

	c := New(12, 2, Style{})
	assert.Equal(t, 3, c.FitText(0, 0, "Air", red, 6))
	assert.Equal(t, 6, c.FitText(4, 0, "Massive Attack", red, 6))
	assert.Equal(t, 4, c.FitText(6, 0, "Dummy", Style{}, 4))

	assert.Equal(t, "Air MaDum…  \n            ", c.Plain())
	assert.Equal(t, Cuts{
		{Full: "Massive Attack", Cells: layout.Rect{Col: 4, Row: 0, Width: 6, Height: 1}, Style: red},
		{Full: "Dummy", Cells: layout.Rect{Col: 6, Row: 0, Width: 4, Height: 1}, Style: Style{}},
	}, c.Cuts())

	cut, ok := c.Cuts().At(7, 0)
	assert.True(t, ok)
	assert.Equal(t, "Dummy", cut.Full, "the cut drawn later lies over the one before")

	_, ok = c.Cuts().At(1, 0)
	assert.False(t, ok, "a text drawn whole is no cut")

	c.Reset(12, 2, Style{})
	assert.Empty(t, c.Cuts())
}
