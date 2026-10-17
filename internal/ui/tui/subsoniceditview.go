// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicEditDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= subsonicEditControls {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Draw draws the dialog in the middle of area: the Name, Server URL, Username and masked Password
// fields, the password reading unchanged in text-dim while it is empty and away from the focus,
// the status line, Test at the left, and Cancel and Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *subsonicEditDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, subsonicWidth, form.Height(subsonicEditFields), pal)
	at := d.focus.At

	fields := []form.Field{
		{Tag: formZone{index: subsonicEditNameControl}, Input: &d.name, Label: stationNameCopy, Focused: at == 0},
		{
			Tag: formZone{index: subsonicEditURLControl}, Input: &d.url, Label: serverURLCopy,
			Focused: at == subsonicEditURLControl,
		},
		{
			Tag: formZone{index: subsonicEditUserControl}, Input: &d.user, Label: usernameCopy,
			Focused: at == subsonicEditUserControl,
		},
		{
			Tag: formZone{index: subsonicEditPasswordControl}, Input: &d.password, Label: passwordCopy,
			Focused: at == subsonicEditPasswordControl,
		},
	}

	form.Draw(cv, &box, fields, &d.status,
		[]form.Button{{
			Tag: formZone{index: subsonicEditTestControl}, Label: testCopy, Kind: form.ButtonSecondary,
			Focused: at == subsonicEditTestControl,
		}},
		[]form.Button{
			{
				Tag: formZone{index: subsonicEditCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == subsonicEditCancelControl,
			},
			{
				Tag: formZone{index: subsonicEditSaveControl}, Label: saveCopy, Kind: form.ButtonPrimary,
				Focused: at == subsonicEditSaveControl,
			},
		}, pal)

	if at != subsonicEditPasswordControl && d.password.Empty() {
		form.DrawUnchanged(cv, &box, subsonicEditPasswordControl, pal)
	}

	if at != subsonicEditURLControl {
		form.DrawPlainWarningAt(cv, &box, &d.url, subsonicEditURLControl, pal)
	}
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *subsonicEditDialog) Gaps() []int {
	return form.Gaps(subsonicEditFields)
}
