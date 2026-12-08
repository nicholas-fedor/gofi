// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Drawer is a dialog drawn in the middle of an area, as the open dialog and the Welcome dialog
// are.
type Drawer interface {
	// Draw draws the dialog in the middle of area.
	Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
}

// GapLister is a dialog that lists which of its rows a short area may leave out.
type GapLister interface {
	// Gaps returns the rows of the dialog that are blank in all its states, counted from its
	// top border. They come in the order a short area leaves them out.
	Gaps() []int
}

// OverDrawer is a dialog that draws over itself once fitted to its area. The theme editor's
// Discard changes in the middle of its box does, and so does a picker menu that hangs from a
// field within the area. Because it draws after the fit, what it draws has every one of its
// rows, whichever rows of its box are left out.
type OverDrawer interface {
	// DrawOver draws over the dialog's box as it shows, within the area the dialog shows over.
	DrawOver(cv *canvas.Canvas, area, box *layout.Rect, pal *style.Palette)
}

// offscreenRows is how tall the area is that a dialog is drawn in off the screen. It is taller
// than any dialog, which lets the dialog take its full height there.
const offscreenRows = 200

// DrawFitted draws a dialog in the middle of an area. A dialog taller than the area is drawn
// whole off the screen and copied in without some of its rows. First the blank rows its Gaps
// name go, in their order. Then, while it is still too tall, its lowest rows above its bottom
// border go. Its box then fits within the area. It never covers what lies around the area, such
// as the borders of the panel the area is in. A dialog that draws over itself with DrawOver then
// draws over its box as it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - shown: the dialog.
//   - pal: the styles to draw with.
func DrawFitted(cv *canvas.Canvas, area *layout.Rect, shown Drawer, pal *style.Palette) {
	tall := layout.Rect{Col: area.Col, Row: 0, Width: area.Width, Height: offscreenRows}
	off := canvas.New(cv.Width(), tall.Height, pal.Base)
	shown.Draw(off, &tall, pal)

	box, ok := Drawn(off)
	if !ok || box.Height <= area.Height {
		shown.Draw(cv, area, pal)

		box.Row = area.Row + (area.Height-box.Height)/layout.Halves
		drawOver(cv, area, &box, shown, pal)

		return
	}

	var gaps []int

	if lister, listed := shown.(GapLister); listed {
		gaps = lister.Gaps()
	}

	rows := KeptRows(box.Height, area.Height, gaps)
	for i := range rows {
		rows[i] += box.Row
	}

	cv.PasteRows(off, rows, box.Col, box.Width, area.Row)

	box.Row, box.Height = area.Row, len(rows)
	drawOver(cv, area, &box, shown, pal)
}

// KeptRows returns the rows of a dialog that fit room rows. It leaves out the gaps, in their
// order, until the rest fits. While that is still too tall, it also leaves out the lowest rows
// above the bottom border. The top and bottom borders are never left out while room holds them.
//
// Parameters:
//   - height: the dialog's height, borders included.
//   - room: how many rows fit.
//   - gaps: the dialog's blank rows, in the order to leave them out.
//
// Returns:
//   - []int: the rows to keep, top down, counted from the top border.
func KeptRows(height, room int, gaps []int) []int {
	left := make(map[int]bool, len(gaps))

	for _, row := range gaps {
		if height-len(left) <= room {
			break
		}

		if row > 0 && row < height-1 {
			left[row] = true
		}
	}

	kept := make([]int, 0, height)

	for row := range height {
		if !left[row] {
			kept = append(kept, row)
		}
	}

	switch {
	case len(kept) <= room:
		return kept
	case room >= style.BorderCells:
		return append(kept[:room-1], height-1)
	default:
		return kept[:max(room, 0)]
	}
}

// drawOver draws what a dialog draws over itself, when it is an OverDrawer, over its box.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - box: the dialog's box as it shows, borders included.
//   - shown: the dialog.
//   - pal: the styles to draw with.
func drawOver(cv *canvas.Canvas, area, box *layout.Rect, shown Drawer, pal *style.Palette) {
	if over, ok := shown.(OverDrawer); ok {
		over.DrawOver(cv, area, box, pal)
	}
}
