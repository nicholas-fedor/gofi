// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicEditDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= subsonicEditControls {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog in the middle of area: the Name, Server URL, Username and masked Password
// fields, the password reading unchanged in text-dim while it is empty and away from the focus,
// the status line, Test at the left, and Cancel and Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *subsonicEditDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := drawFlowDialog(cv, area, d.title, subsonicWidth, formHeight(subsonicEditFields), pal)
	at := d.focus.at

	fields := []formField{
		{tag: formZone{index: subsonicEditNameControl}, field: &d.name, label: stationNameCopy, focused: at == 0},
		{
			tag: formZone{index: subsonicEditURLControl}, field: &d.url, label: serverURLCopy,
			focused: at == subsonicEditURLControl,
		},
		{
			tag: formZone{index: subsonicEditUserControl}, field: &d.user, label: usernameCopy,
			focused: at == subsonicEditUserControl,
		},
		{
			tag: formZone{index: subsonicEditPasswordControl}, field: &d.password, label: passwordCopy,
			focused: at == subsonicEditPasswordControl,
		},
	}

	drawForm(cv, &box, fields, &d.status,
		[]button{{
			tag: formZone{index: subsonicEditTestControl}, label: testCopy, kind: buttonSecondary,
			focused: at == subsonicEditTestControl,
		}},
		[]button{
			{
				tag: formZone{index: subsonicEditCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: at == subsonicEditCancelControl,
			},
			{
				tag: formZone{index: subsonicEditSaveControl}, label: saveCopy, kind: buttonPrimary,
				focused: at == subsonicEditSaveControl,
			},
		}, pal)

	if at != subsonicEditPasswordControl && d.password.empty() {
		drawUnchanged(cv, &box, subsonicEditPasswordControl, pal)
	}

	if at != subsonicEditURLControl {
		drawPlainWarningAt(cv, &box, &d.url, subsonicEditURLControl, pal)
	}
}

// gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as formGaps gives them.
func (d *subsonicEditDialog) gaps() []int {
	return formGaps(subsonicEditFields)
}
