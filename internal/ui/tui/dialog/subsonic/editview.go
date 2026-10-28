// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Draw draws the dialog in the middle of area: the Name, Server URL, Username and masked Password
// fields, the password reading unchanged in text-dim while it is empty and away from the focus,
// the status line, Test at the left, and Cancel and Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *EditDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialog.FormWidth, form.Height(editFields), pal)
	at := d.focus.At

	shown := []form.Field{
		{Tag: dialog.ControlZone{Index: editNameControl}, Input: &d.name, Label: form.NameCopy, Focused: at == 0},
		{
			Tag: dialog.ControlZone{Index: editURLControl}, Input: &d.url, Label: signindialog.ServerURLCopy,
			Focused: at == editURLControl,
		},
		{
			Tag: dialog.ControlZone{Index: editUserControl}, Input: &d.user, Label: signindialog.UsernameCopy,
			Focused: at == editUserControl,
		},
		{
			Tag: dialog.ControlZone{Index: editPasswordControl}, Input: &d.password, Label: signindialog.PasswordCopy,
			Focused: at == editPasswordControl,
		},
	}

	form.Draw(cv, &box, shown, &d.status,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: editTestControl}, Label: signindialog.TestCopy, Kind: form.ButtonSecondary,
			Focused: at == editTestControl,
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

	if at != editPasswordControl && d.password.Empty() {
		form.DrawUnchanged(cv, &box, editPasswordControl, pal)
	}

	if at != editURLControl && httpx.PlainPublic(d.url.Text()) {
		form.DrawPlainWarning(cv, &box, editURLControl, pal)
	}
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *EditDialog) Gaps() []int {
	return form.Gaps(editFields)
}
