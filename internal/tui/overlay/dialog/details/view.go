// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Layout of the details, from the track details board.
const (
	// labelGap is the blank cells between the widest label and the values.
	labelGap = 2
	// closeCopy is the dialog's button.
	closeCopy = "Close"
)

// Draw draws the dialog in the middle of area, as wide as its widest row and no wider than area
// allows.
//
// Each label is dim, with its value muted after it in a column of their own. A value too long for
// the dialog ends in an ellipsis. Close sits at the bottom right in focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *detailsDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	labels := 0
	for _, row := range d.rows {
		labels = max(labels, canvas.Width(row.Label))
	}

	valueCol := labels + labelGap
	content := max(canvas.Width(d.title)+style.BorderCells, form.ButtonWidth(closeCopy))

	for _, row := range d.rows {
		content = max(content, valueCol+canvas.Width(row.Value))
	}

	width := max(content+box.Insets, box.MinWidth)
	rect := box.DrawBox(cv, area, d.title, width, len(d.rows)+box.Chrome, pal)
	textWidth := rect.Width - box.Insets

	for i, row := range d.rows {
		col, line := rect.Col+box.Inset, rect.Row+box.TextRow+i

		cv.Text(col, line, row.Label, pal.Style(theme.TextDim, theme.Surface, false), valueCol)
		cv.Text(col+valueCol, line, canvas.Fit(row.Value, textWidth-valueCol),
			pal.Style(theme.TextMuted, theme.Surface, false), textWidth-valueCol)
	}

	form.DrawButtonRow(cv, &layout.Rect{
		Col: rect.Col + box.Inset, Row: rect.Row + rect.Height - 1 - box.ButtonsUp, Width: textWidth, Height: 1,
	}, nil, []form.Button{
		{Tag: dialog.ControlZone{Index: closeControl}, Label: closeCopy, Kind: form.ButtonPrimary, Focused: true},
	}, pal)
}
