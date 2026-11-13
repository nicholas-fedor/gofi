// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// drawIdleHint draws the idle hint on the album's row of an info block. Where that row is too
// short for it, the hint flows from the artist's row on to the album's. Those are the rooms a
// track's artist and album would take. So the hint reads whole at the narrower players. Only
// what still does not fit is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the block.
//   - row: the title row.
//   - ends: the column just right of the space for each row.
//   - pal: the styles to draw with.
func drawIdleHint(cv *canvas.Canvas, col, row int, ends [layout.BlockRows]int, pal *style.Palette) {
	last := layout.BlockRows - 1
	if canvas.Width(caption.IdleHint) <= ends[last]-col {
		cv.Text(col, row+last, caption.IdleHint, pal.Dim, -1)

		return
	}

	words := strings.Fields(caption.IdleHint)
	first, room := 0, ends[1]-col

	for first < len(words) && canvas.Width(strings.Join(words[:first+1], " ")) <= room {
		first++
	}

	cv.Text(col, row+1, strings.Join(words[:first], " "), pal.Dim, -1)
	cv.Text(col, row+last, canvas.Fit(strings.Join(words[first:], " "), ends[last]-col), pal.Dim, -1)
}
