// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// subsonicWidth is the width of the Add Navidrome / Subsonic dialog, borders included, from
// its flow board.
const subsonicWidth = 64

// subsonicFields is how many fields the Add Navidrome / Subsonic dialog asks for.
const subsonicFields = 3

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= subsonicControls {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog in the middle of area: the Server URL, Username and masked Password
// fields, the status line, Test at the left, and Cancel and Add source at the right. A click on
// a field or its label focuses it, and a click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *subsonicDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, subsonicTitle, subsonicWidth, formHeight(subsonicFields), pal)
	at := d.focus.at

	drawForm(cv, &box, []formField{
		{
			tag: formZone{index: subsonicURLControl}, field: &d.url, label: serverURLCopy,
			focused: at == subsonicURLControl,
		},
		{
			tag: formZone{index: subsonicUserControl}, field: &d.user, label: usernameCopy,
			focused: at == subsonicUserControl,
		},
		{
			tag: formZone{index: subsonicPasswordControl}, field: &d.password, label: passwordCopy,
			focused: at == subsonicPasswordControl,
		},
	}, &d.status,
		[]button{{
			tag: formZone{index: subsonicTestControl}, label: testCopy, kind: buttonSecondary,
			focused: at == subsonicTestControl,
		}},
		[]button{
			{
				tag: formZone{index: subsonicCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: at == subsonicCancelControl,
			},
			{
				tag: formZone{index: subsonicAddControl}, label: addSourceCopy, kind: buttonPrimary,
				focused: at == subsonicAddControl,
			},
		}, pal)
}
