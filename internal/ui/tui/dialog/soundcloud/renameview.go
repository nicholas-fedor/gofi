// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Draw draws the dialog in the middle of area: the Name field, the status line, and Cancel and
// Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *RenameDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialog.FormWidth, form.Height(renameFields), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: dialog.ControlZone{Index: renameNameControl}, Input: &d.name, Label: form.NameCopy,
		Focused: at == renameNameControl,
	}}, &d.status, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: renameCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == renameCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: renameSaveControl}, Label: dialog.SaveCopy, Kind: form.ButtonPrimary,
			Focused: at == renameSaveControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *RenameDialog) Gaps() []int {
	return form.Gaps(renameFields)
}
