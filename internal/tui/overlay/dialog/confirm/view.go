// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Draw draws the dialog in the middle of area. Its frame and lines are drawn as
// [box.DrawConfirm] draws them. Cancel and the action each take clicks, and the one in focus
// is underlined.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons := form.ButtonWidth(box.CancelCopy) + box.ButtonGap + form.ButtonWidth(d.action)
	content := max(canvas.Width(d.title)+style.BorderCells, buttons)

	for _, line := range d.lines {
		content = max(content, canvas.Width(line.Text))
	}

	width := max(content+box.Insets, box.MinWidth)
	rect := box.DrawBox(cv, area, d.title, width, len(d.lines)+box.Chrome, pal)
	textWidth := rect.Width - box.Insets

	for i, line := range d.lines {
		cv.Text(rect.Col+box.Inset, rect.Row+box.TextRow+i, canvas.Fit(line.Text, textWidth),
			pal.Style(line.Tone, theme.Surface, false), textWidth)
	}

	form.DrawButtonRow(cv, &layout.Rect{
		Col: rect.Col + box.Inset, Row: rect.Row + rect.Height - 1 - box.ButtonsUp, Width: textWidth, Height: 1,
	}, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: actionControl}, Label: d.action, Kind: form.ButtonPrimary,
			Focused: d.focus.At == actionControl,
		},
	}, pal)
}
