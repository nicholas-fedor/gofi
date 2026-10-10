// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// buttonKind is how a dialog button is drawn, from the controls board.
type buttonKind int

// statusTone is what the status line of a flow dialog reports.
type statusTone int

// flowStatus is the status line of a flow dialog: what a call in flight is doing, or how the
// last one ended.
type flowStatus struct {
	// text is the line after its mark, or "" for a blank line.
	text string
	// tone picks the mark and its color.
	tone statusTone
}

// formField is one labeled field of a flow dialog's form.
type formField struct {
	// tag is the zone a click on the field and its label hits, or nil for none.
	tag any
	// field is the field.
	field *textField
	// label is the text above the field.
	label string
	// focused reports whether the field has focus.
	focused bool
}

// button is one button of a flow dialog.
type button struct {
	// tag is the zone a click on the button hits, or nil for a button that takes no click.
	tag any
	// label is the text on the button.
	label string
	// kind is how the button is drawn.
	kind buttonKind
	// focused reports whether the button has focus.
	focused bool
}

// Button kinds.
const (
	// buttonPrimary is the dialog's action, in the accent fill and bold, such as Add source.
	buttonPrimary buttonKind = iota + 1
	// buttonSecondary is another action, on the input fill, such as Test.
	buttonSecondary
	// buttonPlain is text alone, such as Cancel.
	buttonPlain
)

// Status tones.
const (
	// toneNone leaves the status line blank.
	toneNone statusTone = iota
	// toneBusy marks a call in flight.
	toneBusy
	// toneDone marks a call that succeeded.
	toneDone
	// toneFailed marks a call that failed, or input the dialog refused.
	toneFailed
)

// Flow dialog glyphs and layout, from the flow boards.
const (
	// glyphDone marks a call that succeeded.
	glyphDone = "✓"
	// glyphUnderline draws the line under the field in focus.
	glyphUnderline = "▔"
	// fieldTextInset is how far a field's text starts inside its fill.
	fieldTextInset = 1
	// formTop is the row of a form's first label, below the top border and a blank row.
	formTop = 2
	// fieldStride is the rows each field of a form takes: its label, its fill, and the row
	// below that holds its line while it has focus.
	fieldStride = 3
	// statusToButtons is how far a form's buttons sit below its status line.
	statusToButtons = 3
	// buttonsToBottom is how far a form's bottom border sits below its buttons.
	buttonsToBottom = 2
)

// dialogArea returns the part of the window the flow dialogs show over: every row above the
// player, across the whole width, as the help overlay does.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - rect: the area.
func dialogArea(width, height int) rect {
	return rect{col: 0, row: 0, width: width, height: height - playerRows(modeFor(width, height))}
}

// drawFlowDialog draws the box of a flow dialog in the middle of area, cut to it: the border in
// the focus color on the surface, with the title in the top border. The box keeps the clicks on
// it from what is under it.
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
//   - rect: the box, including its border.
func drawFlowDialog(cv *canvas.Canvas, area *rect, title string, width, height int, pal *palette) rect {
	width, height = min(width, area.width), min(height, area.height)

	box := rect{
		col: area.col + (area.width-width)/halves, row: area.row + (area.height-height)/halves, width: width,
		height: height,
	}

	drawDialogFrame(cv, &box, title, pal)
	cv.Mark(box.col, box.row, box.width, box.height, dialogZone{})

	return box
}

// drawDialogFrame draws a dialog's box: the border in the focus color on the surface, and the
// title in the top border, in the accent and bold, with a space on either side.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the box, including its border.
//   - title: the title.
//   - pal: the styles to draw with.
func drawDialogFrame(cv *canvas.Canvas, box *rect, title string, pal *palette) {
	surface := pal.style(theme.Text, theme.Surface, false)
	drawRoundBox(cv, box, pal.style(theme.BorderFocus, theme.Surface, false), surface)

	fitted := canvas.Fit(title, max(box.width-dialogInsets, 0))
	written := cv.Text(box.col+margin+1, box.row, fitted, pal.style(theme.Accent, theme.Surface, true), -1)

	cv.Text(box.col+margin, box.row, " ", surface, 1)
	cv.Text(box.col+margin+1+written, box.row, " ", surface, 1)
}

// formHeight returns the height of a form dialog with fields fields: the top border and a
// blank row, the fields, the status line and two blank rows, the buttons, a blank row and the
// bottom border.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - int: the height, borders included.
func formHeight(fields int) int {
	return formTop + fields*fieldStride + statusToButtons + buttonsToBottom + 1
}

// drawForm draws the inside of a form dialog: each field below its label, the status line, and
// the buttons on the row below, the left ones from the left inset and the right ones ending at
// the right inset.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box, including its border.
//   - fields: the fields, top down.
//   - status: the status line.
//   - left: the buttons at the left.
//   - right: the buttons at the right.
//   - pal: the styles to draw with.
func drawForm(
	cv *canvas.Canvas, box *rect, fields []formField, status *flowStatus, left, right []button, pal *palette,
) {
	col, width := box.col+dialogInset, box.width-dialogInsets
	label := pal.style(theme.TextMuted, theme.Surface, false)
	row := box.row + formTop

	for i := range fields {
		cv.Text(col, row, canvas.Fit(fields[i].label, width), label, width)
		drawFormField(cv, &rect{col: col, row: row + 1, width: width, height: 1}, &fields[i], pal)

		if fields[i].tag != nil {
			cv.Mark(col, row, width, 1, fields[i].tag)
		}

		row += fieldStride
	}

	drawStatus(cv, col, row, width, status, pal)
	drawButtonRow(cv, &rect{col: col, row: row + statusToButtons, width: width, height: 1}, left, right, pal)
}

// drawFormField draws a form's field, with the caret and its line while it has focus. A field
// with a tag takes the clicks on its fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field and whether it has focus.
//   - pal: the styles to draw with.
func drawFormField(cv *canvas.Canvas, place *rect, field *formField, pal *palette) {
	if field.tag != nil {
		cv.Mark(place.col, place.row, place.width, 1, field.tag)
	}

	if field.focused {
		drawFocusedField(cv, place, field.field, pal)

		return
	}

	drawField(cv, place, field.field, pal)
}

// drawButtonRow draws a row of buttons: left from the row's first column and right ending at
// its last, each group with dialogButtonGap cells between its buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the row and the columns the buttons span.
//   - left: the buttons at the left.
//   - right: the buttons at the right.
//   - pal: the styles to draw with.
func drawButtonRow(cv *canvas.Canvas, place *rect, left, right []button, pal *palette) {
	drawButtons(cv, place.col, place.row, dialogButtonGap, left, pal)

	width := 0
	for i := range right {
		width += buttonWidth(right[i].label)
	}

	width += dialogButtonGap * max(len(right)-1, 0)
	drawButtons(cv, place.col+place.width-width, place.row, dialogButtonGap, right, pal)
}

// drawField draws a text field without focus on the input fill, its text one cell in. Text
// too long for the fill shows its end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field.
//   - pal: the styles to draw with.
func drawField(cv *canvas.Canvas, place *rect, field *textField, pal *palette) {
	fill := pal.style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.col, place.row, place.width, 1, fill)

	before, after := field.shown()
	room := place.width - fieldTextInset

	cv.Text(place.col+fieldTextInset, place.row, canvas.FitTail(before+after, room), fill, room)
}

// drawFocusedField draws the text field in focus on the input fill: its text one cell in with
// the caret at the cursor, and the line under it in the focus color on the row below. Text too
// long for the fill shows what ends at the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field.
//   - pal: the styles to draw with.
func drawFocusedField(cv *canvas.Canvas, place *rect, field *textField, pal *palette) {
	fill := pal.style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.col, place.row, place.width, 1, fill)

	before, after := field.shown()
	room := place.width - fieldTextInset - caretCells

	if canvas.Width(before)+canvas.Width(after) > room {
		before, after = canvas.FitTail(before, room), ""
	}

	col := place.col + fieldTextInset

	col += cv.Text(col, place.row, before, fill, -1)

	cv.Text(col, place.row, glyphCaret, pal.style(theme.Accent, theme.SurfaceAlt, false), caretCells)
	cv.Text(col+caretCells, place.row, after, fill, max(place.col+place.width-col-caretCells, 0))

	line := pal.style(theme.BorderFocus, theme.Surface, false)
	for i := range place.width {
		cv.Text(place.col+i, place.row+1, glyphUnderline, line, 1)
	}
}

// drawButtons draws a row of buttons from col rightward, gap cells apart.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first button's column.
//   - row: the row.
//   - gap: the cells between buttons.
//   - buttons: the buttons.
//   - pal: the styles to draw with.
func drawButtons(cv *canvas.Canvas, col, row, gap int, buttons []button, pal *palette) {
	for i := range buttons {
		if i > 0 {
			col += gap
		}

		col += drawButton(cv, col, row, &buttons[i], pal)
	}
}

// drawButton draws one button: its label with a space on either side, in the look of its kind.
// A focused button underlines its label. A button with a tag takes the clicks on it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - btn: the button.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the cells the button takes.
func drawButton(cv *canvas.Canvas, col, row int, btn *button, pal *palette) int {
	var style canvas.Style

	switch btn.kind {
	case buttonPrimary:
		style = pal.style(theme.AccentFg, theme.Accent, true)
	case buttonSecondary:
		style = pal.style(theme.Text, theme.SurfaceAlt, false)
	case buttonPlain:
		style = pal.style(theme.Text, theme.Surface, false)
	default:
		style = pal.style(theme.Text, theme.Surface, false)
	}

	label := btn.label

	cv.Text(col, row, " ", style, 1)

	style.Underline = btn.focused

	written := cv.Text(col+1, row, label, style, -1)

	style.Underline = false
	cv.Text(col+1+written, row, " ", style, 1)

	if btn.tag != nil {
		cv.Mark(col, row, written+borderCells, 1, btn.tag)
	}

	return written + borderCells
}

// buttonWidth returns the cells a button with label takes: the label and a space either side.
//
// Parameters:
//   - label: the label.
//
// Returns:
//   - int: the width.
func buttonWidth(label string) int {
	return canvas.Width(label) + borderCells
}

// drawStatus draws the status line of a flow dialog: its mark in the tone's color, then its
// text, cut to width. A blank status draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - width: the cells the line may take.
//   - status: the status.
//   - pal: the styles to draw with.
func drawStatus(cv *canvas.Canvas, col, row, width int, status *flowStatus, pal *palette) {
	var mark string

	var tone theme.Token

	switch status.tone {
	case toneBusy:
		mark, tone = glyphLoading, theme.Accent
	case toneDone:
		mark, tone = glyphDone, theme.Success
	case toneFailed:
		mark, tone = glyphFailed, theme.Error
	case toneNone:
		return
	default:
		return
	}

	cv.Text(col, row, mark, pal.style(tone, theme.Surface, false), 1)

	room := width - canvas.Width(mark) - 1
	cv.Text(col+canvas.Width(mark)+1, row, canvas.Fit(status.text, room), pal.style(theme.Text, theme.Surface, false),
		room)
}
