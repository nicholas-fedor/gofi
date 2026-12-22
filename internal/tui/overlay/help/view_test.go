// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// outsideArea returns the cells of a plain canvas, one cell per rune, that lie outside an area, row
// by row.
//
// Parameters:
//   - plain: the canvas's plain text.
//   - area: the area.
//
// Returns:
//   - string: the cells outside it.
func outsideArea(plain string, area *layout.Rect) string {
	var out strings.Builder

	for i, row := range strings.Split(plain, "\n") {
		cells := []rune(row)
		if i < area.Row || i >= area.Row+area.Height {
			out.WriteString(row)

			continue
		}

		out.WriteString(string(cells[:area.Col]) + string(cells[area.Col+area.Width:]))
	}

	return out.String()
}

// TestDrawStaysInArea covers areas of every size, down to one cell, outside which the overlay never
// draws. An area too small for the box only dims the screen.
func TestDrawStaysInArea(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	for width := 1; width <= 100; width += 3 {
		for height := 1; height <= 32; height++ {
			area := layout.Rect{Col: 2, Row: 1, Width: width, Height: height}
			cv := canvas.New(width+4, height+2, pal.Base)

			for row := range height + 2 {
				cv.Text(0, row, strings.Repeat("x", width+4), pal.Text, -1)
			}

			Draw(cv, &area, boardGroups(), pal)

			outside := outsideArea(cv.Plain(), &area)
			assert.Equal(t, strings.Repeat("x", len([]rune(outside))), outside, "area %dx%d", width, height)
		}
	}

	cv := canvas.New(4, 2, pal.Base)

	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 4, Height: 2}, boardGroups(), pal)
	assert.Equal(t, "    \n    ", cv.Plain(), "no room for the box")
}
