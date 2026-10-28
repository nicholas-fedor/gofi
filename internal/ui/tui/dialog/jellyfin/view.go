// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the Add Jellyfin dialog, from its Quick Connect board.
const (
	// dialogWidth is the dialog's width, borders included.
	dialogWidth = 60
	// formFields is how many fields the password mode asks for, which gives both modes
	// their height.
	formFields = 3
	// quickCodeLabelRow is the row of the code's label.
	quickCodeLabelRow = 6
	// quickCodeRow is the row of the top border of the code's box.
	quickCodeRow = 7
	// quickStatusRow is the row of the status line.
	quickStatusRow = 11
)

// Gaps returns the dialog's blank rows in the order a short area leaves them out. Both modes
// leave the rows of the password mode's form blank, around its status line and buttons.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *Dialog) Gaps() []int {
	return form.Gaps(formFields + d.lead())
}

// Draw draws the dialog in the middle of area. The Quick Connect mode shows the address, then
// the code in its box once the server gave one, the status line, and Use password and Cancel.
// The password mode is the form of the Add Navidrome / Subsonic dialog, with Quick Connect in
// place of Test. In both modes, a plain http address outside a private network gets a dim
// warning under its field once the field loses focus. An edit is 64 cells wide, with the Name
// field first, Save after Cancel in both modes, and an empty password reading unchanged.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	width := dialogWidth
	if d.editing != "" {
		width = dialog.FormWidth
	}

	box := dialog.DrawBox(cv, area, d.title, width, form.Height(formFields+d.lead()), pal)
	at := d.at()

	if d.withPassword {
		d.drawPassword(cv, &box, pal)
	} else {
		d.drawQuickConnect(cv, &box, pal)
	}

	if at != urlControl && httpx.PlainPublic(d.url.Text()) {
		form.DrawPlainWarning(cv, &box, d.lead(), pal)
	}
}

// drawName draws an edit's Name field at the top of the form.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawName(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	cv.Text(col, box.Row+form.Top, form.NameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, box.Row+form.Top, width, 1, d.zone(nameControl))
	form.DrawField(cv, &layout.Rect{Col: col, Row: box.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
		Tag: d.zone(nameControl), Input: &d.name, Label: form.NameCopy,
		Focused: d.at() == nameControl,
	}, pal)
}

// drawPassword draws the password mode inside the dialog's box: the form of the Add Navidrome /
// Subsonic dialog, with an edit's Name first.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawPassword(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	at := d.at()
	fields := []form.Field{
		{Tag: d.zone(urlControl), Input: &d.url, Label: signindialog.ServerURLCopy, Focused: at == urlControl},
		{Tag: d.zone(userControl), Input: &d.user, Label: signindialog.UsernameCopy, Focused: at == userControl},
		{
			Tag: d.zone(passwordControl), Input: &d.password, Label: signindialog.PasswordCopy,
			Focused: at == passwordControl,
		},
	}

	if d.editing != "" {
		fields = append([]form.Field{{
			Tag: d.zone(nameControl), Input: &d.name, Label: form.NameCopy,
			Focused: at == nameControl,
		}}, fields...)
	}

	form.Draw(cv, box, fields, &d.status,
		[]form.Button{{
			Tag: d.zone(quickConnectControl), Label: quickConnectCopy, Kind: form.ButtonSecondary,
			Focused: at == quickConnectControl,
		}},
		[]form.Button{
			{
				Tag: d.zone(cancelControl), Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == cancelControl,
			},
			{
				Tag: d.zone(addControl), Label: d.action, Kind: form.ButtonPrimary,
				Focused: at == addControl,
			},
		}, pal)

	if d.editing != "" && at != passwordControl && d.password.Empty() {
		form.DrawUnchanged(cv, box, len(fields)-1, pal)
	}
}

// drawQuickConnect draws the Quick Connect mode inside the dialog's box, below an edit's Name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawQuickConnect(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	at, shift := d.at(), d.lead()*form.Stride

	if d.editing != "" {
		d.drawName(cv, box, pal)
	}

	cv.Text(col, box.Row+form.Top+shift, signindialog.ServerURLCopy, label, width)

	fill := layout.Rect{Col: col, Row: box.Row + form.Top + shift + 1, Width: width, Height: 1}
	form.DrawField(cv, &fill, &form.Field{
		Tag: d.zone(urlControl), Input: &d.url, Label: signindialog.ServerURLCopy, Focused: at == urlControl,
	}, pal)

	if d.code != "" {
		cv.Text(col, box.Row+quickCodeLabelRow+shift, quickConnectCodeCopy, label, width)
		signindialog.DrawCode(cv, box, box.Row+quickCodeRow+shift, d.code, pal)
	}

	right := []form.Button{{
		Tag: d.zone(quickCancelControl), Label: dialog.CancelCopy, Kind: form.ButtonPlain,
		Focused: at == quickCancelControl,
	}}

	if d.editing != "" {
		right = append(right, form.Button{
			Tag: d.zone(quickSaveControl), Label: dialog.SaveCopy, Kind: form.ButtonPrimary,
			Focused: at == quickSaveControl,
		})
	}

	form.DrawStatus(cv, col, box.Row+quickStatusRow+shift, width, &d.status, pal)

	buttons := layout.Rect{
		Col: col, Row: box.Row + quickStatusRow + shift + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: d.zone(usePasswordControl), Label: usePasswordCopy, Kind: form.ButtonSecondary,
			Focused: at == usePasswordControl,
		}}, right, pal)
}
