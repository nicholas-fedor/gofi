// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package link

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// Layout of the step that shows the account a link linked, from its board, in rows counted from the
// top border.
const (
	// linkedHeight is the step's height, borders included.
	linkedHeight = 7
	// linkedButtonRow is the row of Done.
	linkedButtonRow = 4
)

// DrawLinked draws the step that shows the account a link linked, with the account in the status
// line and then Done at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - look: how the dialog shows, with the line that shows the account and Done.
//   - pal: the styles to draw with.
func DrawLinked(cv *canvas.Canvas, area *layout.Rect, look *kind.Look, pal *style.Palette) {
	rect := box.DrawBox(cv, area, look.Title, look.Width, linkedHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	form.DrawStatus(cv, col, rect.Row+form.Top, width, &look.Status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + linkedButtonRow, Width: width, Height: 1},
		look.Left, look.Right, pal)
}

// LinkedGaps returns the blank rows of the step that shows the account a link linked, in the order
// a short area leaves them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func LinkedGaps() []int {
	return []int{linkedButtonRow - 1, 1, linkedButtonRow + 1}
}
