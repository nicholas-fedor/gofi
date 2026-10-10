// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Import dialog layout, from the Import M3U/PLS board, in rows from the top border.
const (
	// importWidth is the width of the dialog, borders included.
	importWidth = 72
	// importListTop is the row of the first station, below the File field and a blank row.
	importListTop = formTop + fieldStride + 1
	// importRows is how many stations show at once.
	importRows = 6
	// importStatusRow is the row of the status line, below the stations and a blank row.
	importStatusRow = importListTop + importRows + 1
	// importHeight is the height of the dialog, borders included.
	importHeight = importStatusRow + statusToButtons + buttonsToBottom + 1
	// importNameInset is how far a station's name starts after its check box.
	importNameInset = 2
	// importURLInset is how far a station's stream URL starts after its check box.
	importURLInset = 31
	// glyphChecked marks a station Import adds.
	glyphChecked = "■"
	// glyphUnchecked marks a station Import leaves out.
	glyphUnchecked = "□"
)

// draw draws the dialog in the middle of area: the File field, the playlist's stations with
// their check boxes, names and stream URLs, the status line, and Cancel and Import at the right.
// A click on the field focuses it, a click on a station checks or unchecks it, and a click on a
// button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *importDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, importTitle, importWidth, importHeight, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets

	drawLabeledField(cv, &rect{col: col, row: box.row + formTop, width: width, height: 1}, &formField{
		tag: formZone{index: importFileControl}, field: &d.path, label: importFileCopy,
		focused: d.focus.at == importFileControl,
	}, pal)

	d.drawEntries(cv, &rect{col: col, row: box.row + importListTop, width: width, height: importRows}, pal)

	status := box.row + importStatusRow

	drawStatus(cv, col, status, width, &d.status, pal)
	drawButtonRow(cv, &rect{col: col, row: status + statusToButtons, width: width, height: 1}, nil, []button{
		{
			tag: formZone{index: importCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: d.focus.at == importCancelControl,
		},
		{
			tag: formZone{index: importConfirmControl}, label: importCopy, kind: buttonPrimary,
			focused: d.focus.at == importConfirmControl,
		},
	}, pal)
}

// drawEntries draws the stations that show: a filled box in the accent for each one Import adds
// and an empty one in text-dim for the rest, the name, and the stream URL cut to its column. The
// stations the Radio view lists already show in text-dim. While the stations have focus, the one
// under the cursor shows in the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: where the stations go, one row each.
//   - pal: the styles to draw with.
func (d *importDialog) drawEntries(cv *canvas.Canvas, place *rect, pal *palette) {
	offset := scrolled(d.pos.offset, d.pos.cursor, place.height, len(d.entries))
	nameWidth := importURLInset - importNameInset - radioColumnGap
	urlWidth := max(place.width-importURLInset, 0)

	for i := 0; i < place.height && offset+i < len(d.entries); i++ {
		index, row := offset+i, place.row+i
		shown := &d.entries[index]

		mark, markStyle := glyphUnchecked, pal.style(theme.TextDim, theme.Surface, false)
		if shown.checked {
			mark, markStyle = glyphChecked, pal.style(theme.Accent, theme.Surface, false)
		}

		text := pal.style(theme.Text, theme.Surface, false)
		link := pal.style(theme.TextMuted, theme.Surface, false)

		if shown.added {
			text, link = pal.style(theme.TextDim, theme.Surface, false), pal.style(theme.TextDim, theme.Surface, false)
		}

		if index == d.pos.cursor && d.focus.at == importListControl {
			selected := pal.style(theme.SelectionFg, theme.SelectionBg, false)

			markStyle, text, link = selected, pal.style(theme.SelectionFg, theme.SelectionBg, true), selected
			cv.Fill(place.col, row, place.width, 1, selected)
		}

		cv.Text(place.col, row, mark, markStyle, 1)
		cv.Text(place.col+importNameInset, row, canvas.Fit(shown.entry.Name, nameWidth), text, nameWidth)
		cv.Text(place.col+importURLInset, row, canvas.Fit(shown.entry.URL, urlWidth), link, urlWidth)
		cv.Mark(place.col, row, place.width, 1, formZone{index: importControls + index})
	}
}
