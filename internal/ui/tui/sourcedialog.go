// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// confirmDialog is a dialog that asks before an action is taken. It is drawn as the flow
// dialogs are: a box in the focus color on the surface, the title in its top border, its lines
// of text, and a Cancel button beside the primary one at its bottom right.
type confirmDialog struct {
	// title is the title in the top border, such as "Remove Navidrome".
	title string
	// action names the primary button, such as "Remove".
	action string
	// lines are the rows of text, each in its own style on the surface.
	lines []style.Segment
}

// Dialog layout, from the flow boards.
const (
	// dialogInset is how far the text and the buttons stay from the left and right borders:
	// the border and two spaces.
	dialogInset = 3
	// dialogInsets is how many columns of a dialog hold no text: dialogInset on either side.
	dialogInsets = 2 * dialogInset
	// dialogButtonsUp is how far the buttons sit above the bottom border, counting it: the
	// blank row below them and the buttons themselves.
	dialogButtonsUp = 2
	// dialogTextRow is the row of the first line of text, below the top border and a blank row.
	dialogTextRow = 2
	// dialogChrome is how many rows of a dialog hold no line of text: the two borders, the
	// blank rows above and below the text, the buttons and the blank row below them.
	dialogChrome = 6
	// dialogButtonGap is the space between the buttons.
	dialogButtonGap = 2
	// dialogMinWidth is the narrowest a dialog gets, borders included.
	dialogMinWidth = 40
	// dialogMargin is how many cells a dialog keeps clear of each side of the panel it shows
	// over.
	dialogMargin = 2
	// cancelCopy is the button that closes a dialog without taking its action.
	cancelCopy = "Cancel"
	// removeCopy is the action of the remove dialog and the start of its title.
	removeCopy = "Remove"
)

// drawConfirm draws a confirm dialog in the middle of area, over whatever is there. It is as
// wide as its widest line needs, at least dialogMinWidth, and lines too long for area are cut
// short. Its buttons take clicks, and its box keeps the clicks on it from what is under it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel the dialog shows over, including its border.
//   - dialog: the dialog.
//   - pal: the styles to draw with.
func drawConfirm(cv *canvas.Canvas, area *layout.Rect, dialog *confirmDialog, pal *style.Palette) {
	cancel, action := " "+cancelCopy+" ", " "+dialog.action+" "

	buttons := canvas.Width(cancel) + dialogButtonGap + canvas.Width(action)
	content := max(canvas.Width(dialog.title)+style.BorderCells, buttons)

	for _, line := range dialog.lines {
		content = max(content, canvas.Width(line.Text))
	}

	width := min(max(content+dialogInsets, dialogMinWidth), area.Width-2*dialogMargin)
	height := len(dialog.lines) + dialogChrome
	box := layout.Rect{
		Col: area.Col + (area.Width-width)/2, Row: area.Row + (area.Height-height)/2, Width: width, Height: height,
	}

	surface := pal.Style(theme.Text, theme.Surface, false)
	drawDialogFrame(cv, &box, dialog.title, pal)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, dialogZone{})

	textWidth := width - dialogInsets
	for i, line := range dialog.lines {
		cv.Text(box.Col+dialogInset, box.Row+dialogTextRow+i, canvas.Fit(line.Text, textWidth), line.Style, textWidth)
	}

	row := box.Row + height - 1 - dialogButtonsUp
	end := box.Col + width - dialogInset - canvas.Width(action)

	cv.Text(end, row, action, pal.Style(theme.AccentFg, theme.Accent, true), -1)
	cv.Text(end-dialogButtonGap-canvas.Width(cancel), row, cancel, surface, -1)
	cv.Mark(end, row, canvas.Width(action), 1, dialogButtonZone{confirm: true})
	cv.Mark(end-dialogButtonGap-canvas.Width(cancel), row, canvas.Width(cancel), 1, dialogButtonZone{confirm: false})
}
