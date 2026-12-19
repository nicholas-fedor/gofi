// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestPaste covers copying the left columns of a canvas onto another:
//   - the cells land with the source's top left on the cell passed in, with their styles.
//   - a wide character the cut splits becomes a space.
//   - the zones come along, cut to the copied columns, and a zone right of them is not copied.
//   - cells past the canvas are skipped.
func TestPaste(t *testing.T) {
	t.Parallel()

	red := Style{FG: color.RGBA{R: 0xFF, A: 0xFF}}

	src := New(6, 2, Style{})
	src.Text(0, 0, "abc夜d", red, -1)
	src.Text(0, 1, "efghij", Style{}, -1)
	src.Mark(1, 0, 5, 2, "toast")
	src.Mark(5, 0, 1, 2, "right")

	dst := New(8, 3, Style{})
	for row := range 3 {
		dst.Text(0, row, "........", Style{}, -1)
	}

	dst.Paste(src, 3, 1, 4)

	assert.Equal(t, "........\n...abc .\n...efgh.", dst.Plain())
	assert.Equal(t, red, dst.StyleAt(3, 1), "the styles come along")
	assert.Equal(t, Zones{
		{Tag: "toast", Cells: layout.Rect{Col: 4, Row: 1, Width: 3, Height: 2}},
	}, dst.Zones(), "a zone keeps to the copied columns")

	dst = New(4, 1, Style{})
	dst.Paste(src, 2, 0, 6)
	assert.Equal(t, "  ab", dst.Plain(), "the cells past the right edge are cut")
}

// TestPasteRows covers copying some rows of a canvas onto another:
//   - the rows left out close up.
//   - only the columns passed in are copied, with their styles and wide characters.
//   - the zones move with their rows, losing the rows left out and the columns outside.
func TestPasteRows(t *testing.T) {
	t.Parallel()

	red := Style{FG: color.RGBA{R: 0xFF, A: 0xFF}}

	src := New(8, 5, Style{})
	for row, text := range []string{"aaaaaaaa", "bbbbbbbb", "cccccccc", "dd夜ddddd", "eeeeeeee"} {
		src.Text(0, row, text, Style{}, -1)
	}

	src.Text(2, 2, "RR", red, -1)
	src.Mark(1, 0, 6, 5, "box")
	src.Mark(0, 1, 8, 1, "dropped")
	src.Mark(5, 3, 3, 1, "wide")

	dst := New(8, 4, Style{})
	for row := range 4 {
		dst.Text(0, row, "........", Style{}, -1)
	}

	dst.Mark(0, 0, 8, 4, "under")
	dst.PasteRows(src, []int{0, 2, 3, 4}, 1, 6, 0)

	assert.Equal(t, ".aaaaaa.\n.cRRccc.\n.d夜ddd.\n.eeeeee.", dst.Plain())
	assert.Equal(t, red, dst.StyleAt(2, 1), "the styles come along")
	assert.Equal(t, Zones{
		{Tag: "under", Cells: layout.Rect{Col: 0, Row: 0, Width: 8, Height: 4}},
		{Tag: "box", Cells: layout.Rect{Col: 1, Row: 0, Width: 6, Height: 4}},
		{Tag: "wide", Cells: layout.Rect{Col: 5, Row: 2, Width: 2, Height: 1}},
	}, dst.Zones(), "a zone of rows left out goes, and the rest close up and keep to the columns")
}

// TestPasteRowsClips covers rows and columns outside either canvas being skipped.
func TestPasteRowsClips(t *testing.T) {
	t.Parallel()

	src := New(4, 2, Style{})
	src.Text(0, 0, "abcd", Style{}, -1)
	src.Text(0, 1, "efgh", Style{}, -1)

	dst := New(4, 2, Style{})
	dst.PasteRows(src, []int{1, 7}, -2, 10, 1)
	assert.Equal(t, "    \nefgh", dst.Plain(), "a row src lacks is skipped, and the columns keep to both")

	dst = New(4, 2, Style{})
	dst.PasteRows(src, []int{0, 1}, 0, 4, 1)
	assert.Equal(t, "    \nabcd", dst.Plain(), "a row that lands past the bottom is cut")
}
