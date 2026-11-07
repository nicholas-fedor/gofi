// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Station dialog layout, from the Add station and Edit station boards. The dialogs keep the Add
// Navidrome / Subsonic dialog's box, with the Genre and Country fields sharing the third row.
const (
	// fieldRows is how many rows of fields the dialogs hold: Name, Stream URL, and Genre
	// beside Country.
	fieldRows = 3
	// genreWidth is the width of the Genre field. The Country field takes what is left
	// of the row after the gap.
	genreWidth = 38
	// fieldGap is the space between the Genre and Country fields.
	fieldGap = 2
)

// Draw draws the dialog in the middle of area. It shows the Name and Stream URL fields, then the
// Genre and Country fields side by side, then the status line. The Add station dialog has Cancel
// and Add station at the right. The Edit station dialog has Remove at the left and Cancel and
// Save at the right. A click on a field or its label focuses it, and a click on a button presses
// it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, d.Title(), box.FormWidth, form.Height(fieldRows), pal)
	col, width, row := rect.Col+box.Inset, rect.Width-box.Insets, rect.Row+form.Top
	countryCol := col + genreWidth + fieldGap

	places := []struct {
		field *form.Input
		label string
		place layout.Rect
	}{
		{&d.name, form.NameCopy, layout.Rect{Col: col, Row: row, Width: width, Height: 1}},
		{&d.url, streamURLCopy, layout.Rect{Col: col, Row: row + form.Stride, Width: width, Height: 1}},
		{&d.genre, genreCopy, layout.Rect{Col: col, Row: row + 2*form.Stride, Width: genreWidth, Height: 1}},
		{&d.country, countryCopy, layout.Rect{
			Col: countryCol, Row: row + 2*form.Stride, Width: max(col+width-countryCol, 0), Height: 1,
		}},
	}

	for i := range places {
		field := form.Field{
			Tag: dialog.ControlZone{Index: i}, Input: places[i].field, Label: places[i].label, Focused: d.focus.At == i,
		}

		form.DrawLabeledField(cv, &places[i].place, &field, pal)
	}

	statusRow := row + fieldRows*form.Stride
	left, right := d.buttonRow()

	form.DrawStatus(cv, col, statusRow, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: statusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, left, right, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them for its three rows of fields.
func (d *Dialog) Gaps() []int {
	return form.Gaps(fieldRows)
}

// buttonRow returns the dialog's buttons as its row draws them.
//
// Returns:
//   - []form.Button: the buttons at the left: Remove, in the Edit station dialog.
//   - []form.Button: the buttons at the right: Cancel, then Add station or Save.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) buttonRow() (left, right []form.Button) {
	for i, each := range d.buttons() {
		at := Fields + i
		shown := form.Button{
			Tag: dialog.ControlZone{Index: at}, Label: "", Kind: form.ButtonPlain, Focused: d.focus.At == at,
		}

		switch each {
		case removeButton:
			shown.Label, shown.Kind = box.RemoveCopy, form.ButtonSecondary
			left = append(left, shown)

			continue
		case cancelButton:
			shown.Label = box.CancelCopy
		case confirmButton:
			shown.Label, shown.Kind = d.confirmCopy(), form.ButtonPrimary
		default:
			continue
		}

		right = append(right, shown)
	}

	return left, right
}

// confirmCopy returns the label of the dialog's primary button.
//
// Returns:
//   - string: Add station, or Save.
func (d *Dialog) confirmCopy() string {
	if d.edit {
		return box.SaveCopy
	}

	return addStationCopy
}
