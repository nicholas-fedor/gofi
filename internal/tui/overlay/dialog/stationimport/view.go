// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Import dialog layout, from the Import M3U/PLS board, in rows from the top border.
const (
	// boxWidth is the width of the dialog, borders included.
	boxWidth = 72
	// listTop is the row of the first station, below the File field and a blank row.
	listTop = form.Top + form.Stride + 1
	// listRows is how many stations show at once.
	listRows = 6
	// statusRow is the row of the status line, below the stations and a blank row.
	statusRow = listTop + listRows + 1
	// boxHeight is the height of the dialog, borders included.
	boxHeight = statusRow + form.StatusToButtons + form.ButtonsToBottom + 1
	// nameInset is how far a station's name starts after its check box.
	nameInset = 2
	// urlInset is how far a station's stream URL starts after its check box.
	urlInset = 31
	// columnGap is the space between a station's name and its stream URL, as between the Radio
	// view's columns.
	columnGap = 2
)

// Draw draws the dialog in the middle of area. It shows the File field and the playlist's
// stations with their check boxes, names and stream URLs. Then come the status line and Cancel
// and Import at the right. A click on the field focuses it. A click on a station checks or
// unchecks it. A click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *importDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, boxWidth, boxHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	form.DrawLabeledField(cv, &layout.Rect{Col: col, Row: rect.Row + form.Top, Width: width, Height: 1}, &form.Field{
		Tag: dialog.ControlZone{Index: fileControl}, Input: &d.path, Label: form.FileCopy,
		Focused: d.focus.At == fileControl, Width: 0, Beside: false,
	}, pal)

	d.drawEntries(cv, &layout.Rect{Col: col, Row: rect.Row + listTop, Width: width, Height: listRows}, pal)

	status := rect.Row + statusRow

	form.DrawStatus(cv, col, status, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: status + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: importControl}, Label: importCopy, Kind: form.ButtonPrimary,
			Focused: d.focus.At == importControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *importDialog) Gaps() []int {
	buttons := statusRow + form.StatusToButtons

	return []int{buttons - 1, 1, statusRow + 1, buttons + 1, listTop - 1, statusRow - 1}
}

// drawEntries draws the stations that show. Each has a check box, its name and its stream URL
// cut to its column. The box is filled in the accent for each station Import adds and empty in
// text-dim for the rest. The stations the Radio view lists already show in text-dim. While the
// stations have focus, the one under the cursor shows in the selection colors.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: where the stations go, one row each.
//   - pal: the styles to draw with.
func (d *importDialog) drawEntries(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	offset := paging.Scrolled(d.pos.Offset, d.pos.Cursor, place.Height, len(d.entries))
	nameWidth := urlInset - nameInset - columnGap
	urlWidth := max(place.Width-urlInset, 0)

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

		if index == d.pos.Cursor && d.focus.At == listControl {
			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

			markStyle, text, link = selected, pal.Style(theme.SelectionFg, theme.SelectionBg, true), selected
			cv.Fill(place.Col, row, place.Width, 1, selected)
		}

		cv.Text(place.Col, row, mark, markStyle, 1)
		cv.Text(place.Col+nameInset, row, canvas.Fit(shown.entry.Name, nameWidth), text, nameWidth)
		cv.Text(place.Col+urlInset, row, canvas.Fit(shown.entry.URL, urlWidth), link, urlWidth)
		cv.MarkHover(place.Col, row, place.Width, 1, dialog.ControlZone{Index: controls + index})
	}
}
