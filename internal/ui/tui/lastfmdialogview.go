// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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

// click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *lastfmDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.count {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog's step in the middle of area: the form, the page where the user allows
// gofi while the sign-in waits, or the account linked.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *lastfmDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	switch d.phase {
	case lastfmWaiting:
		d.drawWaiting(cv, area, pal)
	case lastfmDone:
		box := drawFlowDialog(cv, area, lastfmTitle, linkWidth, lastfmDoneHeight, pal)
		col, width := box.Col+dialogInset, box.Width-dialogInsets

		drawStatus(cv, col, box.Row+formTop, width, &d.status, pal)
		drawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + lastfmDoneButtonRow, Width: width, Height: 1}, nil,
			[]button{{tag: formZone{index: 0}, label: doneCopy, kind: buttonPrimary, focused: d.focus.at == 0}}, pal)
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
	box := drawFlowDialog(cv, area, lastfmTitle, linkWidth, linkFormHeight(lastfmFormFields), pal)
	at := d.focus.at

	drawLinkIntro(cv, &box, lastfmAccountLeadCopy, lastfmAccountPageCopy, "", pal)
	drawLinkForm(cv, &box, []formField{
		{tag: formZone{index: lastfmKeyControl}, field: &d.apiKey, label: apiKeyCopy, focused: at == lastfmKeyControl},
		{
			tag: formZone{index: lastfmSecretControl}, field: &d.secret, label: sharedSecretCopy,
			focused: at == lastfmSecretControl,
		},
	}, &d.status, []button{
		{
			tag: formZone{index: lastfmCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: at == lastfmCancelControl,
		},
		{
			tag: formZone{index: lastfmContinueControl}, label: continueCopy, kind: buttonPrimary,
			focused: at == lastfmContinueControl,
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
	box := drawFlowDialog(cv, area, lastfmTitle, linkWidth, lastfmWaitHeight, pal)
	col, width := box.Col+dialogInset, box.Width-dialogInsets

	drawLinkIntro(cv, &box, plexOpenCopy, lastfmAuthPageCopy, lastfmAllowCopy, pal)
	drawStatus(cv, col, box.Row+lastfmWaitStatusRow, width, &d.status, pal)
	drawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + lastfmWaitButtonsRow, Width: width, Height: 1},
		[]button{{
			tag: formZone{index: lastfmCopyControl}, label: copyLinkCopy, kind: buttonSecondary,
			focused: d.focus.at == lastfmCopyControl,
		}},
		[]button{{
			tag: formZone{index: lastfmWaitCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: d.focus.at == lastfmWaitCancelControl,
		}}, pal)
}

// gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *lastfmDialog) gaps() []int {
	switch d.phase {
	case lastfmWaiting:
		return []int{lastfmWaitButtonsRow - 1, 1, formTop + 1, lastfmWaitButtonsRow + 1}
	case lastfmDone:
		return []int{lastfmDoneButtonRow - 1, 1, lastfmDoneButtonRow + 1}
	case lastfmForm:
		return linkFormGaps(lastfmFormFields)
	default:
		return linkFormGaps(lastfmFormFields)
	}
}
