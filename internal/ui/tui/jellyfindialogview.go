// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
	return formGaps(jellyfinFields + d.lead())
}

// draw draws the dialog in the middle of area. The Quick Connect mode shows the address, then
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
func (d *jellyfinDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	width := jellyfinWidth
	if d.editing != "" {
		width = subsonicWidth
	}

	box := drawFlowDialog(cv, area, d.title, width, formHeight(jellyfinFields+d.lead()), pal)
	at := d.at()

	if d.withPassword {
		d.drawPassword(cv, &box, pal)
	} else {
		d.drawQuickConnect(cv, &box, pal)
	}

	if at != jellyfinURLControl {
		drawPlainWarningAt(cv, &box, &d.url, d.lead(), pal)
	}
}

// drawName draws an edit's Name field at the top of the form.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawName(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialogInset, box.Width-dialogInsets

	cv.Text(col, box.Row+formTop, stationNameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, box.Row+formTop, width, 1, d.zone(jellyfinNameControl))
	drawFormField(cv, &layout.Rect{Col: col, Row: box.Row + formTop + 1, Width: width, Height: 1}, &formField{
		tag: d.zone(jellyfinNameControl), field: &d.name, label: stationNameCopy,
		focused: d.at() == jellyfinNameControl,
	}, pal)
}

// drawPassword draws the password mode inside the dialog's box: the form of the Add Navidrome /
// Subsonic dialog, with an edit's Name first.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawPassword(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	at := d.at()
	fields := []formField{
		{tag: d.zone(jellyfinURLControl), field: &d.url, label: serverURLCopy, focused: at == jellyfinURLControl},
		{tag: d.zone(jellyfinUserControl), field: &d.user, label: usernameCopy, focused: at == jellyfinUserControl},
		{
			tag: d.zone(jellyfinPasswordControl), field: &d.password, label: passwordCopy,
			focused: at == jellyfinPasswordControl,
		},
	}

	if d.editing != "" {
		fields = append([]formField{{
			tag: d.zone(jellyfinNameControl), field: &d.name, label: stationNameCopy,
			focused: at == jellyfinNameControl,
		}}, fields...)
	}

	drawForm(cv, box, fields, &d.status,
		[]button{{
			tag: d.zone(jellyfinQuickConnectControl), label: quickConnectCopy, kind: buttonSecondary,
			focused: at == jellyfinQuickConnectControl,
		}},
		[]button{
			{
				tag: d.zone(jellyfinCancelControl), label: cancelCopy, kind: buttonPlain,
				focused: at == jellyfinCancelControl,
			},
			{tag: d.zone(jellyfinAddControl), label: d.action, kind: buttonPrimary, focused: at == jellyfinAddControl},
		}, pal)

	if d.editing != "" && at != jellyfinPasswordControl && d.password.empty() {
		drawUnchanged(cv, box, len(fields)-1, pal)
	}
}

// drawQuickConnect draws the Quick Connect mode inside the dialog's box, below an edit's Name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawQuickConnect(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialogInset, box.Width-dialogInsets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	at, shift := d.at(), d.lead()*fieldStride

	if d.editing != "" {
		d.drawName(cv, box, pal)
	}

	cv.Text(col, box.Row+formTop+shift, serverURLCopy, label, width)
	drawFormField(cv, &layout.Rect{Col: col, Row: box.Row + formTop + shift + 1, Width: width, Height: 1}, &formField{
		tag: d.zone(jellyfinURLControl), field: &d.url, label: serverURLCopy, focused: at == jellyfinURLControl,
	}, pal)

	if d.qc != nil {
		cv.Text(col, box.Row+quickCodeLabelRow+shift, quickConnectCodeCopy, label, width)
		drawCodeBox(cv, box, box.Row+quickCodeRow+shift, d.qc.Code(), pal)
	}

	right := []button{{
		tag: d.zone(jellyfinQuickCancelControl), label: cancelCopy, kind: buttonPlain,
		focused: at == jellyfinQuickCancelControl,
	}}

	if d.editing != "" {
		right = append(right, button{
			tag: d.zone(jellyfinQuickSaveControl), label: saveCopy, kind: buttonPrimary,
			focused: at == jellyfinQuickSaveControl,
		})
	}

	drawStatus(cv, col, box.Row+quickStatusRow+shift, width, &d.status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + quickStatusRow + shift + statusToButtons, Width: width, Height: 1}
	drawButtonRow(cv, &buttons,
		[]button{{
			tag: d.zone(jellyfinUsePasswordControl), label: usePasswordCopy, kind: buttonSecondary,
			focused: at == jellyfinUsePasswordControl,
		}}, right, pal)
}
