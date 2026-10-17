// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does. A click on the address focuses it without starting Quick Connect.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *jellyfinDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out. Both modes
// leave the rows of the password mode's form blank, around its status line and buttons.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *jellyfinDialog) Gaps() []int {
	return form.Gaps(jellyfinFields + d.lead())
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
func (d *jellyfinDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	width := jellyfinWidth
	if d.editing != "" {
		width = subsonicWidth
	}

	box := dialog.DrawBox(cv, area, d.title, width, form.Height(jellyfinFields+d.lead()), pal)
	at := d.at()

	if d.withPassword {
		d.drawPassword(cv, &box, pal)
	} else {
		d.drawQuickConnect(cv, &box, pal)
	}

	if at != jellyfinURLControl {
		form.DrawPlainWarningAt(cv, &box, &d.url, d.lead(), pal)
	}
}

// drawName draws an edit's Name field at the top of the form.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawName(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	cv.Text(col, box.Row+form.Top, stationNameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, box.Row+form.Top, width, 1, d.zone(jellyfinNameControl))
	form.DrawField(cv, &layout.Rect{Col: col, Row: box.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
		Tag: d.zone(jellyfinNameControl), Input: &d.name, Label: stationNameCopy,
		Focused: d.at() == jellyfinNameControl,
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
	fields := []form.Field{
		{Tag: d.zone(jellyfinURLControl), Input: &d.url, Label: serverURLCopy, Focused: at == jellyfinURLControl},
		{Tag: d.zone(jellyfinUserControl), Input: &d.user, Label: usernameCopy, Focused: at == jellyfinUserControl},
		{
			Tag: d.zone(jellyfinPasswordControl), Input: &d.password, Label: passwordCopy,
			Focused: at == jellyfinPasswordControl,
		},
	}

	if d.editing != "" {
		fields = append([]form.Field{{
			Tag: d.zone(jellyfinNameControl), Input: &d.name, Label: stationNameCopy,
			Focused: at == jellyfinNameControl,
		}}, fields...)
	}

	form.Draw(cv, box, fields, &d.status,
		[]form.Button{{
			Tag: d.zone(jellyfinQuickConnectControl), Label: quickConnectCopy, Kind: form.ButtonSecondary,
			Focused: at == jellyfinQuickConnectControl,
		}},
		[]form.Button{
			{
				Tag: d.zone(jellyfinCancelControl), Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == jellyfinCancelControl,
			},
			{
				Tag: d.zone(jellyfinAddControl), Label: d.action, Kind: form.ButtonPrimary,
				Focused: at == jellyfinAddControl,
			},
		}, pal)

	if d.editing != "" && at != jellyfinPasswordControl && d.password.Empty() {
		form.DrawUnchanged(cv, box, len(fields)-1, pal)
	}
}

// drawQuickConnect draws the Quick Connect mode inside the dialog's box, below an edit's Name.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *jellyfinDialog) drawQuickConnect(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	at, shift := d.at(), d.lead()*form.Stride

	if d.editing != "" {
		d.drawName(cv, box, pal)
	}

	cv.Text(col, box.Row+form.Top+shift, serverURLCopy, label, width)

	fill := layout.Rect{Col: col, Row: box.Row + form.Top + shift + 1, Width: width, Height: 1}
	form.DrawField(cv, &fill, &form.Field{
		Tag: d.zone(jellyfinURLControl), Input: &d.url, Label: serverURLCopy, Focused: at == jellyfinURLControl,
	}, pal)

	if d.qc != nil {
		cv.Text(col, box.Row+quickCodeLabelRow+shift, quickConnectCodeCopy, label, width)
		drawCodeBox(cv, box, box.Row+quickCodeRow+shift, d.qc.Code(), pal)
	}

	right := []form.Button{{
		Tag: d.zone(jellyfinQuickCancelControl), Label: dialog.CancelCopy, Kind: form.ButtonPlain,
		Focused: at == jellyfinQuickCancelControl,
	}}

	if d.editing != "" {
		right = append(right, form.Button{
			Tag: d.zone(jellyfinQuickSaveControl), Label: saveCopy, Kind: form.ButtonPrimary,
			Focused: at == jellyfinQuickSaveControl,
		})
	}

	form.DrawStatus(cv, col, box.Row+quickStatusRow+shift, width, &d.status, pal)

	buttons := layout.Rect{
		Col: col, Row: box.Row + quickStatusRow + shift + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: d.zone(jellyfinUsePasswordControl), Label: usePasswordCopy, Kind: form.ButtonSecondary,
			Focused: at == jellyfinUsePasswordControl,
		}}, right, pal)
}
