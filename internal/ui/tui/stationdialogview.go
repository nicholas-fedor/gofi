// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
var _ outcome = stationSavedMsg{}

// call returns the dialog that asked for a save of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m stationSavedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// draw draws the dialog in the middle of area: the Name and Stream URL fields, the Genre and
// Country fields side by side, the status line, and the buttons: Cancel and Add station at the
// right, or Remove at the left and Cancel and Save at the right. A click on a field or its label
// focuses it, and a click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *stationDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := drawFlowDialog(cv, area, d.title(), subsonicWidth, formHeight(stationFieldRows), pal)
	col, width, row := box.Col+dialogInset, box.Width-dialogInsets, box.Row+formTop
	countryCol := col + stationGenreWidth + stationFieldGap

	places := []struct {
		field *textField
		label string
		place layout.Rect
	}{
		{&d.name, stationNameCopy, layout.Rect{Col: col, Row: row, Width: width, Height: 1}},
		{&d.url, streamURLCopy, layout.Rect{Col: col, Row: row + fieldStride, Width: width, Height: 1}},
		{&d.genre, genreCopy, layout.Rect{Col: col, Row: row + 2*fieldStride, Width: stationGenreWidth, Height: 1}},
		{&d.country, countryCopy, layout.Rect{
			Col: countryCol, Row: row + 2*fieldStride, Width: max(col+width-countryCol, 0), Height: 1,
		}},
	}

	for i := range places {
		field := formField{
			tag: formZone{index: i}, field: places[i].field, label: places[i].label, focused: d.focus.at == i,
		}

		drawLabeledField(cv, &places[i].place, &field, pal)
	}

	status := row + stationFieldRows*fieldStride
	left, right := d.buttonRow()

	drawStatus(cv, col, status, width, &d.status, pal)
	drawButtonRow(cv, &layout.Rect{Col: col, Row: status + statusToButtons, Width: width, Height: 1}, left, right, pal)
}

// buttonRow returns the dialog's buttons as its row draws them.
//
// Returns:
//   - []button: the buttons at the left: Remove, in the Edit station dialog.
//   - []button: the buttons at the right: Cancel, then Add station or Save.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *stationDialog) buttonRow() (left, right []button) {
	for i, each := range d.buttons() {
		at := stationFields + i
		shown := button{tag: formZone{index: at}, label: "", kind: buttonPlain, focused: d.focus.at == at}

		switch each {
		case stationRemove:
			shown.label, shown.kind = removeCopy, buttonSecondary
			left = append(left, shown)

			continue
		case stationCancel:
			shown.label = cancelCopy
		case stationConfirm:
			shown.label, shown.kind = d.confirmCopy(), buttonPrimary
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
		return saveCopy
	}

	return addStationCopy
}

// drawLabeledField draws a field of a form with its label on the row above, as drawForm draws
// each field, at any place and width. A field with a tag takes the clicks on its label and its
// fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the label's row, and the first column and width the label and the field share.
//   - field: the field, its label and whether it has focus.
//   - pal: the styles to draw with.
func drawLabeledField(cv *canvas.Canvas, place *layout.Rect, field *formField, pal *style.Palette) {
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(place.Col, place.Row, canvas.Fit(field.label, place.Width), label, place.Width)
	drawFormField(cv, &layout.Rect{Col: place.Col, Row: place.Row + 1, Width: place.Width, Height: 1}, field, pal)

	if field.tag != nil {
		cv.Mark(place.Col, place.Row, place.Width, 1, field.tag)
	}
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
