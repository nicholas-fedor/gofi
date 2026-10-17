// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Draw draws the dialog in the middle of area: the Name field, the status line, Link again at the
// left, and Cancel and Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *EditDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialog.FormWidth, form.Height(editFields), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: dialog.ControlZone{Index: editNameControl}, Input: &d.name, Label: form.NameCopy,
		Focused: at == editNameControl,
	}}, &d.status,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: editLinkControl}, Label: linkAgainCopy, Kind: form.ButtonSecondary,
			Focused: at == editLinkControl,
		}},
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: editCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == editCancelControl,
			},
			{
				Tag: dialog.ControlZone{Index: editSaveControl}, Label: dialog.SaveCopy, Kind: form.ButtonPrimary,
				Focused: at == editSaveControl,
			},
		}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *EditDialog) Gaps() []int {
	return form.Gaps(editFields)
}
