// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
	// toneWarn marks a check that found something lacking, such as no JavaScript runtime.
	toneWarn
)

// Flow dialog glyphs and layout, from the flow boards.
const (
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
//   - layout.Rect: the box, including its border.
func drawFlowDialog(
	cv *canvas.Canvas, area *layout.Rect, title string, width, height int, pal *style.Palette,
) layout.Rect {
	width, height = min(width, area.Width), min(height, area.Height)

	box := layout.Rect{
		Col: area.Col + (area.Width-width)/layout.Halves, Row: area.Row + (area.Height-height)/layout.Halves,
		Width: width, Height: height,
	}

	drawDialogFrame(cv, &box, title, pal)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, dialogZone{})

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
func drawDialogFrame(cv *canvas.Canvas, box *layout.Rect, title string, pal *style.Palette) {
	surface := pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, box, pal.Style(theme.BorderFocus, theme.Surface, false), surface)

	fitted := canvas.Fit(title, max(box.Width-dialogInsets, 0))
	written := cv.Text(box.Col+layout.Margin+1, box.Row, fitted, pal.Style(theme.Accent, theme.Surface, true), -1)

	cv.Text(box.Col+layout.Margin, box.Row, " ", surface, 1)
	cv.Text(box.Col+layout.Margin+1+written, box.Row, " ", surface, 1)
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
	cv *canvas.Canvas, box *layout.Rect, fields []formField, status *flowStatus, left, right []button,
	pal *style.Palette,
) {
	col, width := box.Col+dialogInset, box.Width-dialogInsets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	row := box.Row + formTop

	for i := range fields {
		cv.Text(col, row, canvas.Fit(fields[i].label, width), label, width)
		drawFormField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &fields[i], pal)

		if fields[i].tag != nil {
			cv.Mark(col, row, width, 1, fields[i].tag)
		}

		row += fieldStride
	}

	drawStatus(cv, col, row, width, status, pal)
	drawButtonRow(cv, &layout.Rect{Col: col, Row: row + statusToButtons, Width: width, Height: 1}, left, right, pal)
}

// drawFormField draws a form's field, with the caret and its line while it has focus. A field
// with a tag takes the clicks on its fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field and whether it has focus.
//   - pal: the styles to draw with.
func drawFormField(cv *canvas.Canvas, place *layout.Rect, field *formField, pal *style.Palette) {
	if field.tag != nil {
		cv.Mark(place.Col, place.Row, place.Width, 1, field.tag)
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
func drawButtonRow(cv *canvas.Canvas, place *layout.Rect, left, right []button, pal *style.Palette) {
	drawButtons(cv, place.Col, place.Row, dialogButtonGap, left, pal)

	width := 0
	for i := range right {
		width += buttonWidth(right[i].label)
	}

	width += dialogButtonGap * max(len(right)-1, 0)
	drawButtons(cv, place.Col+place.Width-width, place.Row, dialogButtonGap, right, pal)
}

// drawField draws a text field without focus on the input fill, its text one cell in. Text
// too long for the fill shows its end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field.
//   - pal: the styles to draw with.
func drawField(cv *canvas.Canvas, place *layout.Rect, field *textField, pal *style.Palette) {
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.Col, place.Row, place.Width, 1, fill)

	before, after := field.shown()
	room := place.Width - fieldTextInset

	cv.Text(place.Col+fieldTextInset, place.Row, canvas.FitTail(before+after, room), fill, room)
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
func drawFocusedField(cv *canvas.Canvas, place *layout.Rect, field *textField, pal *style.Palette) {
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.Col, place.Row, place.Width, 1, fill)

	before, after := field.shown()
	room := place.Width - fieldTextInset - caretCells

	if canvas.Width(before)+canvas.Width(after) > room {
		before, after = canvas.FitTail(before, room), ""
	}

	col := place.Col + fieldTextInset

	col += cv.Text(col, place.Row, before, fill, -1)

	cv.Text(col, place.Row, style.GlyphCaret, pal.Style(theme.Accent, theme.SurfaceAlt, false), caretCells)
	cv.Text(col+caretCells, place.Row, after, fill, max(place.Col+place.Width-col-caretCells, 0))

	line := pal.Style(theme.BorderFocus, theme.Surface, false)
	for i := range place.Width {
		cv.Text(place.Col+i, place.Row+1, style.GlyphUnderline, line, 1)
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
func drawButtons(cv *canvas.Canvas, col, row, gap int, buttons []button, pal *style.Palette) {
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
func drawButton(cv *canvas.Canvas, col, row int, btn *button, pal *style.Palette) int {
	var paint canvas.Style

	switch btn.kind {
	case buttonPrimary:
		paint = pal.Style(theme.AccentFg, theme.Accent, true)
	case buttonSecondary:
		paint = pal.Style(theme.Text, theme.SurfaceAlt, false)
	case buttonPlain:
		paint = pal.Style(theme.Text, theme.Surface, false)
	default:
		paint = pal.Style(theme.Text, theme.Surface, false)
	}

	label := btn.label

	cv.Text(col, row, " ", paint, 1)

	paint.Underline = btn.focused

	written := cv.Text(col+1, row, label, paint, -1)

	paint.Underline = false
	cv.Text(col+1+written, row, " ", paint, 1)

	if btn.tag != nil {
		cv.Mark(col, row, written+style.BorderCells, 1, btn.tag)
	}

	return written + style.BorderCells
}

// buttonWidth returns the cells a button with label takes: the label and a space either side.
//
// Parameters:
//   - label: the label.
//
// Returns:
//   - int: the width.
func buttonWidth(label string) int {
	return canvas.Width(label) + style.BorderCells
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
func drawStatus(cv *canvas.Canvas, col, row, width int, status *flowStatus, pal *style.Palette) {
	var mark string

	var tone theme.Token

	switch status.tone {
	case toneBusy:
		mark, tone = style.GlyphLoading, theme.Accent
	case toneDone:
		mark, tone = style.GlyphDone, theme.Success
	case toneFailed:
		mark, tone = style.GlyphFailed, theme.Error
	case toneWarn:
		mark, tone = style.GlyphSignIn, theme.Warning
	case toneNone:
		return
	default:
		return
	}

	cv.Text(col, row, mark, pal.Style(tone, theme.Surface, false), 1)

	room := width - canvas.Width(mark) - 1
	cv.Text(col+canvas.Width(mark)+1, row, canvas.Fit(status.text, room), pal.Style(theme.Text, theme.Surface, false),
		room)
}
