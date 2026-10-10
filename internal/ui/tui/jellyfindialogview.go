// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout of the Add Jellyfin dialog, from its Quick Connect board.
const (
	// jellyfinWidth is the dialog's width, borders included.
	jellyfinWidth = 60
	// jellyfinFields is how many fields the password mode asks for, which gives both modes
	// their height.
	jellyfinFields = 3
	// quickCodeLabelRow is the row of the code's label.
	quickCodeLabelRow = 6
	// quickCodeRow is the row of the top border of the code's box.
	quickCodeRow = 7
	// quickStatusRow is the row of the status line.
	quickStatusRow = 11
)

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does. A click on the address focuses it without starting Quick Connect.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *jellyfinDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.count {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// gaps returns the dialog's blank rows in the order a short area leaves them out. Both modes
// leave the rows of the password mode's form blank, around its status line and buttons.
//
// Returns:
//   - []int: the rows, as formGaps gives them.
func (d *jellyfinDialog) gaps() []int {
	return formGaps(jellyfinFields)
}

// draw draws the dialog in the middle of area. The Quick Connect mode shows the address, then
// the code in its box once the server gave one, the status line, and Use password and Cancel.
// The password mode is the form of the Add Navidrome / Subsonic dialog, with Quick Connect in
// place of Test. In both modes, a plain http address outside a private network gets a dim
// warning under its field once the field loses focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, d.title, jellyfinWidth, formHeight(jellyfinFields), pal)
	at := d.focus.at

	if d.withPassword {
		drawForm(cv, &box, []formField{
			{tag: formZone{index: jellyfinURLControl}, field: &d.url, label: serverURLCopy, focused: at == 0},
			{
				tag: formZone{index: jellyfinUserControl}, field: &d.user, label: usernameCopy,
				focused: at == jellyfinUserControl,
			},
			{
				tag: formZone{index: jellyfinPasswordControl}, field: &d.password, label: passwordCopy,
				focused: at == jellyfinPasswordControl,
			},
		}, &d.status,
			[]button{{
				tag: formZone{index: jellyfinQuickConnectControl}, label: quickConnectCopy, kind: buttonSecondary,
				focused: at == jellyfinQuickConnectControl,
			}},
			[]button{
				{
					tag: formZone{index: jellyfinCancelControl}, label: cancelCopy, kind: buttonPlain,
					focused: at == jellyfinCancelControl,
				},
				{
					tag: formZone{index: jellyfinAddControl}, label: d.action, kind: buttonPrimary,
					focused: at == jellyfinAddControl,
				},
			}, pal)
	} else {
		d.drawQuickConnect(cv, &box, pal)
	}

	if at != jellyfinURLControl {
		drawPlainWarning(cv, &box, &d.url, pal)
	}
}

// drawQuickConnect draws the Quick Connect mode inside the dialog's box.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawQuickConnect(cv *canvas.Canvas, box *rect, pal *palette) {
	col, width := box.col+dialogInset, box.width-dialogInsets
	label := pal.style(theme.TextMuted, theme.Surface, false)
	at := d.focus.at

	cv.Text(col, box.row+formTop, serverURLCopy, label, width)
	drawFormField(cv, &rect{col: col, row: box.row + formTop + 1, width: width, height: 1}, &formField{
		tag: formZone{index: jellyfinURLControl}, field: &d.url, label: serverURLCopy,
		focused: at == jellyfinURLControl,
	}, pal)

	if d.qc != nil {
		cv.Text(col, box.row+quickCodeLabelRow, quickConnectCodeCopy, label, width)
		drawCodeBox(cv, box, box.row+quickCodeRow, d.qc.Code(), pal)
	}

	drawStatus(cv, col, box.row+quickStatusRow, width, &d.status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + quickStatusRow + statusToButtons, width: width, height: 1},
		[]button{{
			tag: formZone{index: jellyfinUsePasswordControl}, label: usePasswordCopy, kind: buttonSecondary,
			focused: at == jellyfinUsePasswordControl,
		}},
		[]button{{
			tag: formZone{index: jellyfinQuickCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: at == jellyfinQuickCancelControl,
		}}, pal)
}
