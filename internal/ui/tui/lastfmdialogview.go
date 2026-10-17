// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the Link Last.fm dialog's steps after the form, from their boards.
const (
	// lastfmFormFields is how many fields the form asks for.
	lastfmFormFields = 2
	// lastfmWaitHeight is the dialog's height while the sign-in waits, borders included.
	lastfmWaitHeight = 9
	// lastfmWaitStatusRow is the row of the status line while the sign-in waits.
	lastfmWaitStatusRow = 4
	// lastfmWaitButtonsRow is the row of Copy link and Cancel.
	lastfmWaitButtonsRow = 6
	// lastfmDoneHeight is the dialog's height once the sign-in is done, borders included.
	lastfmDoneHeight = 7
	// lastfmDoneButtonRow is the row of Done.
	lastfmDoneButtonRow = 4
)

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *lastfmDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Draw draws the dialog's step in the middle of area: the form, the page where the user allows
// gofi while the sign-in waits, or the account linked.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *lastfmDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	switch d.phase {
	case lastfmWaiting:
		d.drawWaiting(cv, area, pal)
	case lastfmDone:
		box := dialog.DrawBox(cv, area, lastfmTitle, linkWidth, lastfmDoneHeight, pal)
		col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

		form.DrawStatus(cv, col, box.Row+form.Top, width, &d.status, pal)
		form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + lastfmDoneButtonRow, Width: width, Height: 1}, nil,
			[]form.Button{{
				Tag: dialog.ControlZone{Index: 0}, Label: doneCopy, Kind: form.ButtonPrimary, Focused: d.focus.At == 0,
			}}, pal)
	case lastfmForm:
		d.drawForm(cv, area, pal)
	default:
		d.drawForm(cv, area, pal)
	}
}

// drawForm draws the form: the line that names the page that creates an API account, the
// masked API key and Shared secret fields, the status line, and Cancel and Continue.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *lastfmDialog) drawForm(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, lastfmTitle, linkWidth, linkFormHeight(lastfmFormFields), pal)
	at := d.focus.At

	signin.DrawLinkIntro(cv, &box, lastfmAccountLeadCopy, lastfmAccountPageCopy, "", pal)
	drawLinkForm(cv, &box, []form.Field{
		{
			Tag: dialog.ControlZone{Index: lastfmKeyControl}, Input: &d.apiKey, Label: apiKeyCopy,
			Focused: at == lastfmKeyControl,
		},
		{
			Tag: dialog.ControlZone{Index: lastfmSecretControl}, Input: &d.secret, Label: sharedSecretCopy,
			Focused: at == lastfmSecretControl,
		},
	}, &d.status, []form.Button{
		{
			Tag: dialog.ControlZone{Index: lastfmCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == lastfmCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: lastfmContinueControl}, Label: continueCopy, Kind: form.ButtonPrimary,
			Focused: at == lastfmContinueControl,
		},
	}, pal)
}

// drawWaiting draws the step that waits for the user: the line that names the page where the
// user allows gofi, the status line, and Copy link at the left and Cancel at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *lastfmDialog) drawWaiting(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, lastfmTitle, linkWidth, lastfmWaitHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	signin.DrawLinkIntro(cv, &box, signin.OpenCopy, lastfmAuthPageCopy, lastfmAllowCopy, pal)
	form.DrawStatus(cv, col, box.Row+lastfmWaitStatusRow, width, &d.status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + lastfmWaitButtonsRow, Width: width, Height: 1},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: lastfmCopyControl}, Label: signin.CopyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == lastfmCopyControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: lastfmWaitCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == lastfmWaitCancelControl,
		}}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *lastfmDialog) Gaps() []int {
	switch d.phase {
	case lastfmWaiting:
		return []int{lastfmWaitButtonsRow - 1, 1, form.Top + 1, lastfmWaitButtonsRow + 1}
	case lastfmDone:
		return []int{lastfmDoneButtonRow - 1, 1, lastfmDoneButtonRow + 1}
	case lastfmForm:
		return linkFormGaps(lastfmFormFields)
	default:
		return linkFormGaps(lastfmFormFields)
	}
}
