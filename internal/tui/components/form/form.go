// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Field is one labeled field of a flow dialog's form.
type Field struct {
	// Tag is the zone a click on the field and its label hits, or nil for none.
	Tag any
	// Input is the field, or nil for a field's room left blank.
	Input *Input
	// Label is the text above the field.
	Label string
	// Width is the field's width, or 0 for the rest of its row.
	Width int
	// Focused reports whether the field has focus.
	Focused bool
	// Beside reports whether the field shares the row of the field before it, two cells to its
	// right, as a station's Country shares its Genre's.
	Beside bool
}

// Focus is the order the controls of a form take focus in, and the control that has it.
type Focus struct {
	// At is the control in focus.
	At int
	// Count is how many controls take focus.
	Count int
}

// Flow dialog glyphs and layout, from the flow boards.
const (
	// TextInset is how far a field's text starts inside its fill.
	TextInset = 1
	// Top is the row of a form's first label, below the top border and a blank row.
	Top = 2
	// Stride is the rows each field of a form takes: its label, its fill, and the row
	// below that holds its line while it has focus.
	Stride = 3
	// StatusToButtons is how far a form's buttons sit below its status line.
	StatusToButtons = 3
	// ButtonsToBottom is how far a form's bottom border sits below its buttons.
	ButtonsToBottom = 2
	// besideGap is the space between two fields that share a row.
	besideGap = 2
)

// Labels the dialogs' forms share.
const (
	// NameCopy labels the field that names a source, a station or a playlist.
	NameCopy = "Name"
	// FileCopy labels the field that names a file to import, such as a theme or a playlist of
	// stations.
	FileCopy = "File"
)

// The plain http warning of the Add dialogs.
const (
	// plainWarningCopy warns that a server address sends credentials unencrypted. No board
	// shows it.
	plainWarningCopy = style.GlyphFailed + " Not encrypted" + style.Separator + "use https"
	// plainWarningRow is how far the warning's row sits below its field's label. It is the row
	// under the field's fill, which holds the field's line while it has focus.
	plainWarningRow = 2
	// UnchangedCopy fills an empty password that keeps the stored credentials.
	UnchangedCopy = "unchanged"
)

// Gaps returns the blank rows of a form dialog with fields rows of fields, as Height lays it out.
// They come in the order a short area leaves them out: the two between the status line and the
// buttons, the one below the top border, and the one below the buttons.
//
// Parameters:
//   - fields: the number of rows of fields, as Rows counts them.
//
// Returns:
//   - []int: the rows, counted from the top border.
func Gaps(fields int) []int {
	status := Top + fields*Stride
	buttons := status + StatusToButtons

	return []int{buttons - 1, 1, status + 1, buttons + 1}
}

// Height returns the height of a form dialog with fields rows of fields: the top border and a
// blank row, the fields, the status line and two blank rows, the buttons, a blank row and the
// bottom border.
//
// Parameters:
//   - fields: the number of rows of fields, as Rows counts them.
//
// Returns:
//   - int: the height, borders included.
func Height(fields int) int {
	return Top + fields*Stride + StatusToButtons + ButtonsToBottom + 1
}

// Draw draws the inside of a form dialog: each field below its label, at the place Places gives
// it, then the status line. The buttons sit on the row below, the left ones from the left inset
// and the right ones ending at the right inset. A field without an input leaves its room blank, so
// a box sized for more fields than it shows keeps its status line and buttons in place.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box, including its border.
//   - fields: the fields, top down.
//   - status: the status line.
//   - left: the buttons at the left.
//   - right: the buttons at the right.
//   - pal: the styles to draw with.
func Draw(
	cv *canvas.Canvas, rect *layout.Rect, fields []Field, status *Status, left, right []Button,
	pal *style.Palette,
) {
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	places := Places(rect, fields)

	for i := range fields {
		if fields[i].Input != nil {
			DrawLabeledField(cv, &places[i], &fields[i], pal)
		}
	}

	row := rect.Row + Top + Rows(fields)*Stride

	DrawStatus(cv, col, row, width, status, pal)
	DrawButtonRow(cv, &layout.Rect{Col: col, Row: row + StatusToButtons, Width: width, Height: 1}, left, right, pal)
}

// Places returns where a form dialog's fields go, as Draw draws them. Each field takes a row of
// its own, as wide as it says or the rest of the row, unless it shares the row of the field before
// it.
//
// Parameters:
//   - rect: the dialog's box, including its border.
//   - fields: the fields, top down.
//
// Returns:
//   - []layout.Rect: each field's label row, with the first column and the width the label and
//     the field share.
func Places(rect *layout.Rect, fields []Field) []layout.Rect {
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	places := make([]layout.Rect, 0, len(fields))
	row, next := rect.Row+Top-Stride, col

	for i := range fields {
		at := col
		if fields[i].Beside {
			at = next + besideGap
		} else {
			row += Stride
		}

		place := layout.Rect{Col: at, Row: row, Width: max(col+width-at, 0), Height: 1}
		if fields[i].Width > 0 {
			place.Width = fields[i].Width
		}

		next = place.Col + place.Width
		places = append(places, place)
	}

	return places
}

// Rows returns how many rows a form dialog's fields take, each a row of its own unless it shares
// the row of the field before it.
//
// Parameters:
//   - fields: the fields.
//
// Returns:
//   - int: the rows.
func Rows(fields []Field) int {
	rows := 0

	for i := range fields {
		if !fields[i].Beside {
			rows++
		}
	}

	return rows
}

// DrawField draws a form's field, with the caret and its line while it has focus. A field
// with a tag takes the clicks on its fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field and whether it has focus.
//   - pal: the styles to draw with.
func DrawField(cv *canvas.Canvas, place *layout.Rect, field *Field, pal *style.Palette) {
	if field.Tag != nil {
		cv.Mark(place.Col, place.Row, place.Width, 1, field.Tag)
	}

	if field.Focused {
		DrawFocusedInput(cv, place, field.Input, pal)

		return
	}

	drawInput(cv, place, field.Input, pal)
}

// DrawLabeledField draws a field of a form with its label on the row above, as Draw draws
// each field. It draws at any place and width. A field with a tag takes the clicks on its label
// and its fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the label's row, and the first column and width the label and the field share.
//   - field: the field, its label and whether it has focus.
//   - pal: the styles to draw with.
func DrawLabeledField(cv *canvas.Canvas, place *layout.Rect, field *Field, pal *style.Palette) {
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(place.Col, place.Row, canvas.Fit(field.Label, place.Width), label, place.Width)
	DrawField(cv, &layout.Rect{Col: place.Col, Row: place.Row + 1, Width: place.Width, Height: 1}, field, pal)

	if field.Tag != nil {
		cv.Mark(place.Col, place.Row, place.Width, 1, field.Tag)
	}
}

// Move handles the keys that move the focus: tab and down to the next control, and shift+tab
// and up to the one before.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key moved the focus.
func (r *Focus) Move(key string) bool {
	switch key {
	case keymap.NextFocus, keymap.Down:
		r.Next()
	case keymap.PrevFocus, keymap.Up:
		r.prev()
	default:
		return false
	}

	return true
}

// Next moves the focus to the next control, from the last one back to the first.
func (r *Focus) Next() {
	r.At = (r.At + 1) % max(r.Count, 1)
}

// prev moves the focus to the control before, from the first one round to the last.
func (r *Focus) prev() {
	r.At = (r.At - 1 + max(r.Count, 1)) % max(r.Count, 1)
}

// DrawPlainWarning draws a dim warning on the row under a form's address field, where its line
// shows while it has focus. The caller draws it for an address that sends credentials
// unencrypted, such as plain http outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the address field's place, as [Places] gives it.
//   - pal: the styles to draw with.
func DrawPlainWarning(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	dim := pal.Style(theme.TextDim, theme.Surface, false)

	cv.Text(place.Col, place.Row+plainWarningRow, canvas.Fit(plainWarningCopy, place.Width), dim, place.Width)
}

// DrawUnchanged writes unchanged in text-dim in an empty password field away from the focus,
// whose stored credentials an edit keeps.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the field's place, as [Places] gives it.
//   - pal: the styles to draw with.
func DrawUnchanged(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	col, width := place.Col+TextInset, place.Width-TextInset

	cv.Text(col, place.Row+1, canvas.Fit(UnchangedCopy, width), pal.Style(theme.TextDim, theme.SurfaceAlt, false),
		width)
}
