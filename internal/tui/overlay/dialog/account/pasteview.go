// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Layout of a form under a header and of the wait for the browser, from their boards, in rows
// counted from the top border.
const (
	// headerValueRow is the row of the header's value, below its note and a blank row.
	headerValueRow = 3
	// headerFieldsRow is the row of the first label of a form under a header.
	headerFieldsRow = 5
	// pasteStatusRow is the wait's status line, below the line that names the page.
	pasteStatusRow = 4
	// pasteFieldRow is the label of the field the browser's address is pasted in.
	pasteFieldRow = 6
	// pasteButtonsRow is the row of Copy link and Cancel.
	pasteButtonsRow = pasteFieldRow + form.Stride + 1
	// pasteHeight is the wait's height, borders included.
	pasteHeight = pasteButtonsRow + form.ButtonsToBottom + 1
	// cancelOverhang is how far the wait's Cancel reaches into the right inset, as its board
	// draws it.
	cancelOverhang = 1
)

// drawHeader draws the form of a kind with a header: the header's note in text-dim, its value
// after its label, the fields, and the buttons. The status line shows between the fields and the
// buttons only while it says something, which moves the buttons down.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawHeader(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons, header := d.headerButtonsRow(), d.kind.Header
	rect := box.DrawBox(cv, area, d.title, d.kind.Width, buttons+form.ButtonsToBottom+1, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(col, rect.Row+form.Top, canvas.Fit(header.Note, width), pal.Style(theme.TextDim, theme.Surface, false),
		width)

	lead := cv.Text(col, rect.Row+headerValueRow, header.Label, label, width)
	cv.Text(col+lead, rect.Row+headerValueRow, canvas.Fit(header.Value, max(width-lead, 0)),
		pal.Style(theme.Text, theme.Surface, false), max(width-lead, 0))

	row := rect.Row + headerFieldsRow

	for i, field := range d.formFields() {
		shown := form.Field{
			Tag: dialog.ControlZone{Index: i}, Input: d.input(field.Name), Label: field.Label,
			Focused: d.focus.At == i,
		}

		cv.Text(col, row, canvas.Fit(field.Label, width), label, width)
		cv.Mark(col, row, width, 1, shown.Tag)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &shown, pal)

		row += form.Stride
	}

	form.DrawStatus(cv, col, rect.Row+d.headerStatusRow(), width, &d.status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + buttons, Width: width, Height: 1},
		d.leftButtons(), d.rightButtons(), pal)
}

// drawPaste draws the wait for the browser: the line that names the page where the user approves
// the sign-in, the status line, the field the browser's address is pasted in, and Copy link at
// the left and Cancel at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawPaste(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, d.title, d.kind.Width, pasteHeight, pal)
	col, width, paste := rect.Col+box.Inset, rect.Width-box.Insets, d.shown().Paste
	row, tag := rect.Row+pasteFieldRow, dialog.ControlZone{Index: 0}

	signindialog.DrawLinkIntro(cv, &rect, signindialog.OpenCopy, paste.Page, paste.After, pal)
	form.DrawStatus(cv, col, rect.Row+pasteStatusRow, width, &d.status, pal)

	cv.Text(col, row, canvas.Fit(paste.Label, width), pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, row, width, 1, tag)
	form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
		Tag: tag, Input: &d.paste.address, Label: paste.Label, Focused: d.focus.At == 0,
	}, pal)

	form.DrawButtonRow(cv, &layout.Rect{
		Col: col, Row: rect.Row + pasteButtonsRow, Width: width + cancelOverhang, Height: 1,
	}, d.leftButtons(), d.rightButtons(), pal)
}

// headerShows reports whether the dialog draws its form under the kind's header, which only an
// add or a sign-in of a kind with one does.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) headerShows() bool {
	return d.kind.Header != nil && d.mode != modeEdit
}

// headerStatusRow returns the row of the status line of a form under a header, below its fields.
//
// Returns:
//   - int: the row, counted from the top border.
func (d *Dialog) headerStatusRow() int {
	return headerFieldsRow + len(d.formFields())*form.Stride
}

// headerButtonsRow returns the row of the buttons of a form under a header: right after the
// status line's row while the status line is blank, and below it and two blank rows while it
// says something.
//
// Returns:
//   - int: the row, counted from the top border.
func (d *Dialog) headerButtonsRow() int {
	if d.status.Tone == form.ToneNone {
		return d.headerStatusRow() + 1
	}

	return d.headerStatusRow() + form.StatusToButtons
}

// headerGaps returns the blank rows of a form under a header in the order a short area leaves
// them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) headerGaps() []int {
	return []int{1, headerFieldsRow - 1, d.headerButtonsRow() + 1}
}

// pasteGaps returns the blank rows of the wait for the browser in the order a short area leaves
// them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func pasteGaps() []int {
	return []int{pasteButtonsRow - 1, 1, pasteStatusRow + 1, pasteButtonsRow + 1}
}
