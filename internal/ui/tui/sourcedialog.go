// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	lines []segment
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
func drawConfirm(cv *canvas.Canvas, area *rect, dialog *confirmDialog, pal *palette) {
	cancel, action := " "+cancelCopy+" ", " "+dialog.action+" "

	content := max(canvas.Width(dialog.title)+borderCells, canvas.Width(cancel)+dialogButtonGap+canvas.Width(action))
	for _, line := range dialog.lines {
		content = max(content, canvas.Width(line.text))
	}

	width := min(max(content+dialogInsets, dialogMinWidth), area.width-2*dialogMargin)
	height := len(dialog.lines) + dialogChrome
	box := rect{
		col: area.col + (area.width-width)/2, row: area.row + (area.height-height)/2, width: width, height: height,
	}

	surface := pal.style(theme.Text, theme.Surface, false)
	drawRoundBox(cv, &box, pal.style(theme.BorderFocus, theme.Surface, false), surface)
	cv.Mark(box.col, box.row, box.width, box.height, dialogZone{})

	title := canvas.Fit(dialog.title, width-dialogInsets)
	written := cv.Text(box.col+margin+1, box.row, title, pal.style(theme.Accent, theme.Surface, true), -1)

	cv.Text(box.col+margin, box.row, " ", surface, 1)
	cv.Text(box.col+margin+1+written, box.row, " ", surface, 1)

	textWidth := width - dialogInsets
	for i, line := range dialog.lines {
		cv.Text(box.col+dialogInset, box.row+dialogTextRow+i, canvas.Fit(line.text, textWidth), line.style, textWidth)
	}

	row := box.row + height - 1 - dialogButtonsUp
	end := box.col + width - dialogInset - canvas.Width(action)

	cv.Text(end, row, action, pal.style(theme.AccentFg, theme.Accent, true), -1)
	cv.Text(end-dialogButtonGap-canvas.Width(cancel), row, cancel, surface, -1)
	cv.Mark(end, row, canvas.Width(action), 1, dialogButtonZone{confirm: true})
	cv.Mark(end-dialogButtonGap-canvas.Width(cancel), row, canvas.Width(cancel), 1, dialogButtonZone{confirm: false})
}
