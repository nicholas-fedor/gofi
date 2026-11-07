// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/widget/dialog"
)

// ButtonKind is how a dialog button is drawn, from the controls board.
type ButtonKind int

// Button is one button of a flow dialog.
type Button struct {
	// Tag is the zone a click on the button hits, or nil for a button that takes no click.
	Tag any
	// Label is the text on the button.
	Label string
	// Kind is how the button is drawn.
	Kind ButtonKind
	// Focused reports whether the button has focus.
	Focused bool
}

// Button kinds.
const (
	// ButtonPrimary is the dialog's action, in the accent fill and bold, such as Add source.
	ButtonPrimary ButtonKind = iota + 1
	// ButtonSecondary is another action, on the input fill, such as Test.
	ButtonSecondary
	// ButtonPlain is text alone, such as Cancel.
	ButtonPlain
)

// DrawButtonRow draws a row of buttons: left from the row's first column and right ending at
// its last, each group with [dialog.ButtonGap] cells between its buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the row and the columns the buttons span.
//   - left: the buttons at the left.
//   - right: the buttons at the right.
//   - pal: the styles to draw with.
func DrawButtonRow(cv *canvas.Canvas, place *layout.Rect, left, right []Button, pal *style.Palette) {
	DrawButtons(cv, place.Col, place.Row, dialog.ButtonGap, left, pal)

	width := 0
	for i := range right {
		width += ButtonWidth(right[i].Label)
	}

	width += dialog.ButtonGap * max(len(right)-1, 0)
	DrawButtons(cv, place.Col+place.Width-width, place.Row, dialog.ButtonGap, right, pal)
}

// DrawButtons draws a row of buttons from col rightward, gap cells apart.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first button's column.
//   - row: the row.
//   - gap: the cells between buttons.
//   - buttons: the buttons.
//   - pal: the styles to draw with.
func DrawButtons(cv *canvas.Canvas, col, row, gap int, buttons []Button, pal *style.Palette) {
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
func drawButton(cv *canvas.Canvas, col, row int, btn *Button, pal *style.Palette) int {
	var paint canvas.Style

	switch btn.Kind {
	case ButtonPrimary:
		paint = pal.Style(theme.AccentFg, theme.Accent, true)
	case ButtonSecondary:
		paint = pal.Style(theme.Text, theme.SurfaceAlt, false)
	case ButtonPlain:
		paint = pal.Style(theme.Text, theme.Surface, false)
	default:
		paint = pal.Style(theme.Text, theme.Surface, false)
	}

	label := btn.Label

	cv.Text(col, row, " ", paint, 1)

	paint.Underline = btn.Focused

	written := cv.Text(col+1, row, label, paint, -1)

	paint.Underline = false
	cv.Text(col+1+written, row, " ", paint, 1)

	if btn.Tag != nil {
		cv.Mark(col, row, written+style.BorderCells, 1, btn.Tag)
	}

	return written + style.BorderCells
}

// ButtonWidth returns the cells a button with label takes: the label and a space either side.
//
// Parameters:
//   - label: the label.
//
// Returns:
//   - int: the width.
func ButtonWidth(label string) int {
	return canvas.Width(label) + style.BorderCells
}
