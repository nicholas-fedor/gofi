// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Station dialog layout, from the Add station and Edit station boards. The dialogs keep the Add
// Navidrome / Subsonic dialog's box, with the Genre and Country fields sharing the third row.
const (
	// stationFieldRows is how many rows of fields the dialogs hold: Name, Stream URL, and Genre
	// beside Country.
	stationFieldRows = 3
	// stationGenreWidth is the width of the Genre field. The Country field takes what is left
	// of the row after the gap.
	stationGenreWidth = 38
	// stationFieldGap is the space between the Genre and Country fields.
	stationFieldGap = 2
)

// The outcome of a save names the dialog that asked.
var _ dialog.Outcome = stationSavedMsg{}

// Call returns the dialog that asked for a save of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m stationSavedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Draw draws the dialog in the middle of area: the Name and Stream URL fields, the Genre and
// Country fields side by side, the status line, and the buttons: Cancel and Add station at the
// right, or Remove at the left and Cancel and Save at the right. A click on a field or its label
// focuses it, and a click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *stationDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title(), dialog.FormWidth, form.Height(stationFieldRows), pal)
	col, width, row := box.Col+dialog.Inset, box.Width-dialog.Insets, box.Row+form.Top
	countryCol := col + stationGenreWidth + stationFieldGap

	places := []struct {
		field *form.Input
		label string
		place layout.Rect
	}{
		{&d.name, form.NameCopy, layout.Rect{Col: col, Row: row, Width: width, Height: 1}},
		{&d.url, streamURLCopy, layout.Rect{Col: col, Row: row + form.Stride, Width: width, Height: 1}},
		{&d.genre, genreCopy, layout.Rect{Col: col, Row: row + 2*form.Stride, Width: stationGenreWidth, Height: 1}},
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

	status := row + stationFieldRows*form.Stride
	left, right := d.buttonRow()

	form.DrawStatus(cv, col, status, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: status + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, left, right, pal)
}

// buttonRow returns the dialog's buttons as its row draws them.
//
// Returns:
//   - []form.Button: the buttons at the left: Remove, in the Edit station dialog.
//   - []form.Button: the buttons at the right: Cancel, then Add station or Save.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *stationDialog) buttonRow() (left, right []form.Button) {
	for i, each := range d.buttons() {
		at := stationFields + i
		shown := form.Button{
			Tag: dialog.ControlZone{Index: at}, Label: "", Kind: form.ButtonPlain, Focused: d.focus.At == at,
		}

		switch each {
		case stationRemove:
			shown.Label, shown.Kind = removeCopy, form.ButtonSecondary
			left = append(left, shown)

			continue
		case stationCancel:
			shown.Label = dialog.CancelCopy
		case stationConfirm:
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
func (d *stationDialog) confirmCopy() string {
	if d.editor != nil {
		return dialog.SaveCopy
	}

	return addStationCopy
}

// noStation returns the station a dialog edits when it edits none.
//
// Returns:
//   - radioStation: the zero station.
func noStation() radioStation {
	return radioStation{
		added: time.Time{}, name: "", url: "", genre: "", codec: "", country: "", kbps: 0,
		decoder: audio.DecoderUnknown, id: 0, variable: false, favorite: false,
	}
}
