// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/widget/dialog"
)

// Draw draws the dialog in the middle of area: the Folder field, the status line, and Cancel
// and Add at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, title, dialog.FormWidth, form.Height(1), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: dialog.ControlZone{Index: FieldControl}, Input: &d.folder, Label: labelCopy,
		Focused: at == FieldControl,
	}}, &d.status, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: CancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == CancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: AddControl}, Label: addCopy, Kind: form.ButtonPrimary,
			Focused: at == AddControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *Dialog) Gaps() []int {
	return form.Gaps(1)
}
