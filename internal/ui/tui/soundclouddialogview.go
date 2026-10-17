// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout of the SoundCloud dialog, from its boards, in rows counted from the top border.
const (
	// soundcloudWidth is the dialog's width, borders included.
	soundcloudWidth = 64
	// soundcloudRedirectRow is the row of the redirect address, below the line that names the
	// app's page.
	soundcloudRedirectRow = 3
	// soundcloudFieldsRow is the row of the form's first label.
	soundcloudFieldsRow = 5
	// soundcloudStatusRow is the form's status line, which shows only while it says something.
	soundcloudStatusRow = soundcloudFieldsRow + 2*fieldStride
	// soundcloudWaitStatusRow is the wait's status line.
	soundcloudWaitStatusRow = 4
	// soundcloudPasteRow is the label of the field the browser's address is pasted in.
	soundcloudPasteRow = 6
	// soundcloudWaitButtonsRow is the row of Copy link and Cancel.
	soundcloudWaitButtonsRow = soundcloudPasteRow + fieldStride + 1
	// soundcloudWaitHeight is the wait's height, borders included.
	soundcloudWaitHeight = soundcloudWaitButtonsRow + buttonsToBottom + 1
	// soundcloudCancelOverhang is how far the wait's Cancel reaches into the right inset, as its
	// board draws it.
	soundcloudCancelOverhang = 1
)

// click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.count {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog's step in the middle of area: the form, or the wait for approval.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *soundcloudDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	if d.phase == soundcloudAuthorize {
		d.drawWait(cv, area, pal)

		return
	}

	d.drawForm(cv, area, pal)
}

// drawForm draws the form: the line that names the app's page in text-dim, the redirect address
// to register with the app, the Client ID field and the masked Client secret field, and Cancel
// and Add source at the right. The status line shows between the fields and the buttons only
// while it says something, which moves the buttons down.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *soundcloudDialog) drawForm(cv *canvas.Canvas, area *rect, pal *palette) {
	buttons := d.formButtonsRow()
	box := drawFlowDialog(cv, area, d.title, soundcloudWidth, buttons+buttonsToBottom+1, pal)
	col, width, at := box.col+dialogInset, box.width-dialogInsets, d.focus.at
	label := pal.style(theme.TextMuted, theme.Surface, false)

	cv.Text(col, box.row+formTop, canvas.Fit(soundcloudAppCopy, width), pal.style(theme.TextDim, theme.Surface, false),
		width)

	lead := cv.Text(col, box.row+soundcloudRedirectRow, redirectLabelCopy, label, width)
	cv.Text(col+lead, box.row+soundcloudRedirectRow, canvas.Fit(soundcloud.RedirectURI, max(width-lead, 0)),
		pal.style(theme.Text, theme.Surface, false), max(width-lead, 0))

	row := box.row + soundcloudFieldsRow

	for _, field := range []formField{
		{
			tag: formZone{index: soundcloudIDControl}, field: &d.id, label: clientIDCopy,
			focused: at == soundcloudIDControl,
		},
		{
			tag: formZone{index: soundcloudSecretControl}, field: &d.secret, label: clientSecretCopy,
			focused: at == soundcloudSecretControl,
		},
	} {
		cv.Text(col, row, canvas.Fit(field.label, width), label, width)
		cv.Mark(col, row, width, 1, field.tag)
		drawFormField(cv, &rect{col: col, row: row + 1, width: width, height: 1}, &field, pal)

		row += fieldStride
	}

	drawStatus(cv, col, box.row+soundcloudStatusRow, width, &d.status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + buttons, width: width, height: 1}, nil, []button{
		{
			tag: formZone{index: soundcloudCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: at == soundcloudCancelControl,
		},
		{
			tag: formZone{index: soundcloudAddControl}, label: addSourceCopy, kind: buttonPrimary,
			focused: at == soundcloudAddControl,
		},
	}, pal)
}

// drawWait draws the step that waits for the user: the line that names the page where the user
// allows gofi, the status line, the field the browser's address is pasted in, and Copy link at
// the left and Cancel at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *soundcloudDialog) drawWait(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, d.title, soundcloudWidth, soundcloudWaitHeight, pal)
	col, width, at := box.col+dialogInset, box.width-dialogInsets, d.focus.at
	row := box.row + soundcloudPasteRow
	tag := formZone{index: soundcloudAddressControl}

	drawLinkIntro(cv, &box, plexOpenCopy, soundcloudAuthorizeCopy, soundcloudAllowCopy, pal)
	drawStatus(cv, col, box.row+soundcloudWaitStatusRow, width, &d.status, pal)

	cv.Text(col, row, canvas.Fit(pasteLabelCopy, width), pal.style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, row, width, 1, tag)
	drawFormField(cv, &rect{col: col, row: row + 1, width: width, height: 1}, &formField{
		tag: tag, field: &d.address, label: pasteLabelCopy, focused: at == soundcloudAddressControl,
	}, pal)

	drawButtonRow(cv, &rect{
		col: col, row: box.row + soundcloudWaitButtonsRow, width: width + soundcloudCancelOverhang, height: 1,
	}, []button{{
		tag: formZone{index: soundcloudCopyControl}, label: copyLinkCopy, kind: buttonSecondary,
		focused: at == soundcloudCopyControl,
	}}, []button{{
		tag: formZone{index: soundcloudWaitCancelControl}, label: cancelCopy, kind: buttonPlain,
		focused: at == soundcloudWaitCancelControl,
	}}, pal)
}

// formButtonsRow returns the row of the form's buttons: right after the status line's row while
// the status line is blank, and below it and two blank rows while it says something.
//
// Returns:
//   - int: the row, counted from the top border.
func (d *soundcloudDialog) formButtonsRow() int {
	if d.status.tone == toneNone {
		return soundcloudStatusRow + 1
	}

	return soundcloudStatusRow + statusToButtons
}

// gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *soundcloudDialog) gaps() []int {
	if d.phase == soundcloudAuthorize {
		return []int{soundcloudWaitButtonsRow - 1, 1, soundcloudWaitStatusRow + 1, soundcloudWaitButtonsRow + 1}
	}

	return []int{1, soundcloudFieldsRow - 1, d.formButtonsRow() + 1}
}
