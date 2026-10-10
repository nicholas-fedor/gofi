// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// dialogDrawer is a dialog drawn in the middle of an area, as the flow dialogs and the Welcome
// dialog are.
type dialogDrawer interface {
	// draw draws the dialog in the middle of area.
	draw(cv *canvas.Canvas, area *rect, pal *palette)
}

// gapLister is a dialog that names the rows of it that a short area may leave out.
type gapLister interface {
	// gaps returns the rows of the dialog, counted from its top border, that hold nothing in
	// any of its states, in the order a short area leaves them out.
	gaps() []int
}

// offscreenRows is how tall the area is that a dialog is drawn in off the screen, taller than
// any dialog, so the dialog takes its full height there.
const offscreenRows = 200

// drawFitted draws a dialog in the middle of area. A dialog taller than area is drawn whole off
// the screen and copied in without some of its rows: first the blank rows its gaps name, in
// their order, and then, while it is still too tall, its lowest rows above its bottom border.
// Its box then keeps to area, so it never covers what lies around area, such as the borders of
// the panel area lies in.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - dialog: the dialog.
//   - pal: the styles to draw with.
func drawFitted(cv *canvas.Canvas, area *rect, dialog dialogDrawer, pal *palette) {
	tall := rect{col: area.col, row: 0, width: area.width, height: offscreenRows}
	off := canvas.New(cv.Width(), tall.height, pal.base)
	dialog.draw(off, &tall, pal)

	box, ok := dialogBox(off)
	if !ok || box.height <= area.height {
		dialog.draw(cv, area, pal)

		return
	}

	var gaps []int

	if lister, listed := dialog.(gapLister); listed {
		gaps = lister.gaps()
	}

	rows := keptRows(box.height, area.height, gaps)
	for i := range rows {
		rows[i] += box.row
	}

	cv.PasteRows(off, rows, box.col, box.width, area.row)
}

// dialogArea returns the part of the window the dialogs and the help overlay show over. In the
// full layout it is every row above the player, across the whole width, as the boards place
// them. In the compact layout it is the inside of the main panel, below the header and the tab
// strip, so a box never mixes its corners with the panel's.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - rect: the area.
func dialogArea(width, height int) rect {
	if modeFor(width, height) == modeCompact {
		panel := mainPanelRect(width, height)

		return rect{
			col: panel.col + 1, row: panel.row + 1, width: panel.width - borderCells,
			height: panel.height - borderCells,
		}
	}

	return rect{col: 0, row: 0, width: width, height: height - playerRows(modeFor(width, height))}
}

// dialogBox returns the box a dialog drew, as its dialog zone covers it.
//
// Parameters:
//   - cv: the canvas the dialog drew on.
//
// Returns:
//   - rect: the box, including its border.
//   - bool: whether the canvas holds a dialog's box.
func dialogBox(cv *canvas.Canvas) (rect, bool) {
	for _, zone := range cv.Zones() {
		if _, ok := zone.Tag.(dialogZone); ok {
			return rect{col: zone.Col, row: zone.Row, width: zone.Width, height: zone.Height}, true
		}
	}

	return rect{col: 0, row: 0, width: 0, height: 0}, false
}

// formGaps returns the blank rows of a form dialog with fields fields, as formHeight lays it out,
// in the order a short area leaves them out: the two between the status line and the buttons,
// the one below the top border, and the one below the buttons.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - []int: the rows, counted from the top border.
func formGaps(fields int) []int {
	status := formTop + fields*fieldStride
	buttons := status + statusToButtons

	return []int{buttons - 1, 1, status + 1, buttons + 1}
}

// keptRows returns the rows of a dialog that fit room rows: every row but the gaps, taken in
// their order until the rest fits, and, while that is still too tall, but the lowest rows above
// the bottom border. The top and bottom borders are never left out while room holds them.
//
// Parameters:
//   - height: the dialog's height, borders included.
//   - room: how many rows fit.
//   - gaps: the dialog's blank rows, in the order to leave them out.
//
// Returns:
//   - []int: the rows to keep, top down, counted from the top border.
func keptRows(height, room int, gaps []int) []int {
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
	case room >= borderCells:
		return append(kept[:room-1], height-1)
	default:
		return kept[:max(room, 0)]
	}
}
