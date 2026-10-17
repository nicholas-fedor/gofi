// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// dialogDrawer is a dialog drawn in the middle of an area, as the flow dialogs and the Welcome
// dialog are.
type dialogDrawer interface {
	// draw draws the dialog in the middle of area.
	draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
}

// gapLister is a dialog that names the rows of it that a short area may leave out.
type gapLister interface {
	// gaps returns the rows of the dialog, counted from its top border, that hold nothing in
	// any of its states, in the order a short area leaves them out.
	gaps() []int
}

// fullDialog is a flow dialog too wide for the compact layout, such as the theme editor, which
// shows only in the full layout. In a smaller window it is kept with what it holds, but draws
// nothing and takes no key, and it shows again once the window grows back.
type fullDialog interface {
	// fullOnly marks the dialog.
	fullOnly()
}

// overDrawer is a dialog that draws a dialog of its own over it, such as the theme editor's
// Discard changes, in the middle of its box as the box shows once fitted to its area, so the
// dialog over it keeps every row whatever rows of its box are left out.
type overDrawer interface {
	// drawOver draws over the dialog's box as it shows.
	drawOver(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette)
}

// offscreenRows is how tall the area is that a dialog is drawn in off the screen, taller than
// any dialog, so the dialog takes its full height there.
const offscreenRows = 200

// drawFitted draws a dialog in the middle of area. A dialog taller than area is drawn whole off
// the screen and copied in without some of its rows: first the blank rows its gaps name, in
// their order, and then, while it is still too tall, its lowest rows above its bottom border.
// Its box then keeps to area, so it never covers what lies around area, such as the borders of
// the panel area lies in. A dialog that draws over itself then draws over its box as it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - dialog: the dialog.
//   - pal: the styles to draw with.
func drawFitted(cv *canvas.Canvas, area *layout.Rect, dialog dialogDrawer, pal *style.Palette) {
	tall := layout.Rect{Col: area.Col, Row: 0, Width: area.Width, Height: offscreenRows}
	off := canvas.New(cv.Width(), tall.Height, pal.Base)
	dialog.draw(off, &tall, pal)

	box, ok := dialogBox(off)
	if !ok || box.Height <= area.Height {
		dialog.draw(cv, area, pal)

		box.Row = area.Row + (area.Height-box.Height)/layout.Halves
		drawOver(cv, &box, dialog, pal)

		return
	}

	var gaps []int

	if lister, listed := dialog.(gapLister); listed {
		gaps = lister.gaps()
	}

	rows := keptRows(box.Height, area.Height, gaps)
	for i := range rows {
		rows[i] += box.Row
	}

	cv.PasteRows(off, rows, box.Col, box.Width, area.Row)

	box.Row, box.Height = area.Row, len(rows)
	drawOver(cv, &box, dialog, pal)
}

// drawOver draws what a dialog draws over itself, when it is an overDrawer, over its box.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box as it shows, borders included.
//   - dialog: the dialog.
//   - pal: the styles to draw with.
func drawOver(cv *canvas.Canvas, box *layout.Rect, dialog dialogDrawer, pal *style.Palette) {
	if over, ok := dialog.(overDrawer); ok {
		over.drawOver(cv, box, pal)
	}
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
//   - layout.Rect: the area.
func dialogArea(width, height int) layout.Rect {
	if layout.For(width, height) == layout.Compact {
		panel := mainPanelRect(width, height)

		return layout.Rect{
			Col: panel.Col + 1, Row: panel.Row + 1, Width: panel.Width - style.BorderCells,
			Height: panel.Height - style.BorderCells,
		}
	}

	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height - playerRows(layout.For(width, height))}
}

// dialogBox returns the box a dialog drew, as its dialog zone covers it.
//
// Parameters:
//   - cv: the canvas the dialog drew on.
//
// Returns:
//   - layout.Rect: the box, including its border.
//   - bool: whether the canvas holds a dialog's box.
func dialogBox(cv *canvas.Canvas) (layout.Rect, bool) {
	for _, zone := range cv.Zones() {
		if _, ok := zone.Tag.(dialogZone); ok {
			return layout.Rect{Col: zone.Col, Row: zone.Row, Width: zone.Width, Height: zone.Height}, true
		}
	}

	return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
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
	case room >= style.BorderCells:
		return append(kept[:room-1], height-1)
	default:
		return kept[:max(room, 0)]
	}
}

// dialogShows reports whether the open flow dialog shows in a window: in the compact and full
// layouts, or only in the full layout for a fullDialog.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a flow dialog is open and shows.
func (vw *view) dialogShows(width, height int) bool {
	if vw.dialog == nil {
		return false
	}

	if _, full := vw.dialog.(fullDialog); full {
		return layout.For(width, height) == layout.Full
	}

	return layout.Browses(layout.For(width, height))
}
