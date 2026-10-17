// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Import dialog layout, from the Import M3U/PLS board, in rows from the top border.
const (
	// importWidth is the width of the dialog, borders included.
	importWidth = 72
	// importListTop is the row of the first station, below the File field and a blank row.
	importListTop = form.Top + form.Stride + 1
	// importRows is how many stations show at once.
	importRows = 6
	// importStatusRow is the row of the status line, below the stations and a blank row.
	importStatusRow = importListTop + importRows + 1
	// importHeight is the height of the dialog, borders included.
	importHeight = importStatusRow + form.StatusToButtons + form.ButtonsToBottom + 1
	// importNameInset is how far a station's name starts after its check box.
	importNameInset = 2
	// importURLInset is how far a station's stream URL starts after its check box.
	importURLInset = 31
)

// Draw draws the dialog in the middle of area: the File field, the playlist's stations with
// their check boxes, names and stream URLs, the status line, and Cancel and Import at the right.
// A click on the field focuses it, a click on a station checks or unchecks it, and a click on a
// button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *importDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, importTitle, importWidth, importHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	form.DrawLabeledField(cv, &layout.Rect{Col: col, Row: box.Row + form.Top, Width: width, Height: 1}, &form.Field{
		Tag: dialog.ControlZone{Index: importFileControl}, Input: &d.path, Label: importFileCopy,
		Focused: d.focus.At == importFileControl,
	}, pal)

	d.drawEntries(cv, &layout.Rect{Col: col, Row: box.Row + importListTop, Width: width, Height: importRows}, pal)

	status := box.Row + importStatusRow

	form.DrawStatus(cv, col, status, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: status + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: importCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == importCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: importConfirmControl}, Label: importCopy, Kind: form.ButtonPrimary,
			Focused: d.focus.At == importConfirmControl,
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
func (d *importDialog) drawEntries(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	offset := paging.Scrolled(d.pos.Offset, d.pos.Cursor, place.Height, len(d.entries))
	nameWidth := importURLInset - importNameInset - radioColumnGap
	urlWidth := max(place.Width-importURLInset, 0)

	for i := 0; i < place.Height && offset+i < len(d.entries); i++ {
		index, row := offset+i, place.Row+i
		shown := &d.entries[index]

		mark, markStyle := style.GlyphUnchecked, pal.Style(theme.TextDim, theme.Surface, false)
		if shown.checked {
			mark, markStyle = style.GlyphChecked, pal.Style(theme.Accent, theme.Surface, false)
		}

		text := pal.Style(theme.Text, theme.Surface, false)
		link := pal.Style(theme.TextMuted, theme.Surface, false)

		if shown.added {
			text, link = pal.Style(theme.TextDim, theme.Surface, false), pal.Style(theme.TextDim, theme.Surface, false)
		}

		if index == d.pos.Cursor && d.focus.At == importListControl {
			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

			markStyle, text, link = selected, pal.Style(theme.SelectionFg, theme.SelectionBg, true), selected
			cv.Fill(place.Col, row, place.Width, 1, selected)
		}

		cv.Text(place.Col, row, mark, markStyle, 1)
		cv.Text(place.Col+importNameInset, row, canvas.Fit(shown.entry.Name, nameWidth), text, nameWidth)
		cv.Text(place.Col+importURLInset, row, canvas.Fit(shown.entry.URL, urlWidth), link, urlWidth)
		cv.Mark(place.Col, row, place.Width, 1, dialog.ControlZone{Index: importControls + index})
	}
}
