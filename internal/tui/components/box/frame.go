// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Zone is the box of a dialog, which keeps the clicks outside it from the zones under it.
type Zone struct{}

// Dialog layout, from the flow boards.
const (
	// Inset is how far the text and the buttons stay from the left and right borders: the border
	// and two spaces.
	Inset = 3
	// Insets is how many columns of a dialog hold no text: Inset on either side.
	Insets = 2 * Inset
	// ButtonsUp is how far the buttons sit above the bottom border, counting it: the blank row
	// below them and the buttons themselves.
	ButtonsUp = 2
	// TextRow is the row of the first line of text, below the top border and a blank row.
	TextRow = 2
	// Chrome is how many rows of a dialog hold no line of text: the two borders, the blank rows
	// above and below the text, the buttons and the blank row below them.
	Chrome = 6
	// ButtonGap is the space between the buttons.
	ButtonGap = 2
	// MinWidth is the narrowest a dialog gets, borders included.
	MinWidth = 40
	// margin is how many cells a dialog keeps clear of each side of the panel it shows over.
	margin = 2
	// FormWidth is the width of a dialog that asks for a form, such as Add Navidrome / Subsonic,
	// borders included.
	FormWidth = 64
	// CancelCopy is the button that closes a dialog without taking its action.
	CancelCopy = "Cancel"
	// SaveCopy is the button that saves what a dialog edits.
	SaveCopy = "Save"
	// RemoveCopy is the button that removes what a dialog asks about, and starts its title.
	RemoveCopy = "Remove"
	// ContinueCopy is the button that carries out a dialog's choice or moves on to its next step.
	ContinueCopy = "Continue"
)

// DrawBox draws the box of a dialog in the middle of area, cut to it: the border in the focus
// color on the surface, with the title in the top border. The box keeps the clicks on it from
// what is under it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - title: the title.
//   - width: the dialog's width, borders included.
//   - height: the dialog's height, borders included.
//   - pal: the styles to draw with.
//
// Returns:
//   - layout.Rect: the box, including its border.
func DrawBox(cv *canvas.Canvas, area *layout.Rect, title string, width, height int, pal *style.Palette) layout.Rect {
	width, height = min(width, area.Width), min(height, area.Height)

	box := layout.Rect{
		Col: area.Col + (area.Width-width)/layout.Halves, Row: area.Row + (area.Height-height)/layout.Halves,
		Width: width, Height: height,
	}

	drawFrame(cv, &box, title, pal)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, Zone{})

	return box
}

// drawFrame draws a dialog's box with the border in the focus color on the surface. The title
// sits in the top border in the accent and bold, with a space on either side.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the box, including its border.
//   - title: the title.
//   - pal: the styles to draw with.
func drawFrame(cv *canvas.Canvas, box *layout.Rect, title string, pal *style.Palette) {
	surface := pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, box, pal.Style(theme.BorderFocus, theme.Surface, false), surface)

	fitted := canvas.Fit(title, max(box.Width-Insets, 0))
	written := cv.Text(box.Col+layout.Margin+1, box.Row, fitted, pal.Style(theme.Accent, theme.Surface, true), -1)

	cv.Text(box.Col+layout.Margin, box.Row, " ", surface, 1)
	cv.Text(box.Col+layout.Margin+1+written, box.Row, " ", surface, 1)
}

// drawnBox returns the box a dialog drew, as its [Zone] covers it.
//
// Parameters:
//   - cv: the canvas the dialog drew on.
//
// Returns:
//   - layout.Rect: the box, including its border.
//   - bool: whether the canvas holds a dialog's box.
func drawnBox(cv *canvas.Canvas) (layout.Rect, bool) {
	for _, zone := range cv.Zones() {
		if _, ok := zone.Tag.(Zone); ok {
			return layout.Rect{Col: zone.Col, Row: zone.Row, Width: zone.Width, Height: zone.Height}, true
		}
	}

	return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
}
