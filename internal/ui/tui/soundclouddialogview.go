// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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
	soundcloudStatusRow = soundcloudFieldsRow + 2*form.Stride
	// soundcloudWaitStatusRow is the wait's status line.
	soundcloudWaitStatusRow = 4
	// soundcloudPasteRow is the label of the field the browser's address is pasted in.
	soundcloudPasteRow = 6
	// soundcloudWaitButtonsRow is the row of Copy link and Cancel.
	soundcloudWaitButtonsRow = soundcloudPasteRow + form.Stride + 1
	// soundcloudWaitHeight is the wait's height, borders included.
	soundcloudWaitHeight = soundcloudWaitButtonsRow + form.ButtonsToBottom + 1
	// soundcloudCancelOverhang is how far the wait's Cancel reaches into the right inset, as its
	// board draws it.
	soundcloudCancelOverhang = 1
)

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Draw draws the dialog's step in the middle of area: the form, or the wait for approval.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *soundcloudDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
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
func (d *soundcloudDialog) drawForm(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons := d.formButtonsRow()
	box := dialog.DrawBox(cv, area, d.title, soundcloudWidth, buttons+form.ButtonsToBottom+1, pal)
	col, width, at := box.Col+dialog.Inset, box.Width-dialog.Insets, d.focus.At
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(col, box.Row+form.Top, canvas.Fit(soundcloudAppCopy, width), pal.Style(theme.TextDim, theme.Surface, false),
		width)

	lead := cv.Text(col, box.Row+soundcloudRedirectRow, redirectLabelCopy, label, width)
	cv.Text(col+lead, box.Row+soundcloudRedirectRow, canvas.Fit(soundcloud.RedirectURI, max(width-lead, 0)),
		pal.Style(theme.Text, theme.Surface, false), max(width-lead, 0))

	row := box.Row + soundcloudFieldsRow

	for _, field := range []form.Field{
		{
			Tag: formZone{index: soundcloudIDControl}, Input: &d.id, Label: clientIDCopy,
			Focused: at == soundcloudIDControl,
		},
		{
			Tag: formZone{index: soundcloudSecretControl}, Input: &d.secret, Label: clientSecretCopy,
			Focused: at == soundcloudSecretControl,
		},
	} {
		cv.Text(col, row, canvas.Fit(field.Label, width), label, width)
		cv.Mark(col, row, width, 1, field.Tag)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &field, pal)

		row += form.Stride
	}

	form.DrawStatus(cv, col, box.Row+soundcloudStatusRow, width, &d.status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + buttons, Width: width, Height: 1}, nil, []form.Button{
		{
			Tag: formZone{index: soundcloudCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == soundcloudCancelControl,
		},
		{
			Tag: formZone{index: soundcloudAddControl}, Label: addSourceCopy, Kind: form.ButtonPrimary,
			Focused: at == soundcloudAddControl,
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
func (d *soundcloudDialog) drawWait(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, soundcloudWidth, soundcloudWaitHeight, pal)
	col, width, at := box.Col+dialog.Inset, box.Width-dialog.Insets, d.focus.At
	row := box.Row + soundcloudPasteRow
	tag := formZone{index: soundcloudAddressControl}

	drawLinkIntro(cv, &box, plexOpenCopy, soundcloudAuthorizeCopy, soundcloudAllowCopy, pal)
	form.DrawStatus(cv, col, box.Row+soundcloudWaitStatusRow, width, &d.status, pal)

	cv.Text(col, row, canvas.Fit(pasteLabelCopy, width), pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, row, width, 1, tag)
	form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
		Tag: tag, Input: &d.address, Label: pasteLabelCopy, Focused: at == soundcloudAddressControl,
	}, pal)

	form.DrawButtonRow(cv, &layout.Rect{
		Col: col, Row: box.Row + soundcloudWaitButtonsRow, Width: width + soundcloudCancelOverhang, Height: 1,
	}, []form.Button{{
		Tag: formZone{index: soundcloudCopyControl}, Label: copyLinkCopy, Kind: form.ButtonSecondary,
		Focused: at == soundcloudCopyControl,
	}}, []form.Button{{
		Tag: formZone{index: soundcloudWaitCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
		Focused: at == soundcloudWaitCancelControl,
	}}, pal)
}

// formButtonsRow returns the row of the form's buttons: right after the status line's row while
// the status line is blank, and below it and two blank rows while it says something.
//
// Returns:
//   - int: the row, counted from the top border.
func (d *soundcloudDialog) formButtonsRow() int {
	if d.status.Tone == form.ToneNone {
		return soundcloudStatusRow + 1
	}

	return soundcloudStatusRow + form.StatusToButtons
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *soundcloudDialog) Gaps() []int {
	if d.phase == soundcloudAuthorize {
		return []int{soundcloudWaitButtonsRow - 1, 1, soundcloudWaitStatusRow + 1, soundcloudWaitButtonsRow + 1}
	}

	return []int{1, soundcloudFieldsRow - 1, d.formButtonsRow() + 1}
}
