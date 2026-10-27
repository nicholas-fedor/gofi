// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the SoundCloud dialog, from its boards, in rows counted from the top border.
const (
	// dialogWidth is the dialog's width, borders included.
	dialogWidth = 64
	// redirectRow is the row of the redirect address, below the line that names the
	// app's page.
	redirectRow = 3
	// fieldsRow is the row of the form's first label.
	fieldsRow = 5
	// statusRow is the form's status line, which shows only while it says something.
	statusRow = fieldsRow + 2*form.Stride
	// waitStatusRow is the wait's status line.
	waitStatusRow = 4
	// pasteRow is the label of the field the browser's address is pasted in.
	pasteRow = 6
	// waitButtonsRow is the row of Copy link and Cancel.
	waitButtonsRow = pasteRow + form.Stride + 1
	// waitHeight is the wait's height, borders included.
	waitHeight = waitButtonsRow + form.ButtonsToBottom + 1
	// cancelOverhang is how far the wait's Cancel reaches into the right inset, as its
	// board draws it.
	cancelOverhang = 1
)

// Draw draws the dialog's step in the middle of area: the form, or the wait for approval.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.phase == phaseAuthorize {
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
func (d *Dialog) drawForm(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons := d.formButtonsRow()
	box := dialog.DrawBox(cv, area, d.title, dialogWidth, buttons+form.ButtonsToBottom+1, pal)
	col, width, at := box.Col+dialog.Inset, box.Width-dialog.Insets, d.focus.At
	label := pal.Style(theme.TextMuted, theme.Surface, false)

	cv.Text(col, box.Row+form.Top, canvas.Fit(appCopy, width), pal.Style(theme.TextDim, theme.Surface, false),
		width)

	lead := cv.Text(col, box.Row+redirectRow, redirectLabelCopy, label, width)
	cv.Text(col+lead, box.Row+redirectRow, canvas.Fit(soundcloud.RedirectURI, max(width-lead, 0)),
		pal.Style(theme.Text, theme.Surface, false), max(width-lead, 0))

	row := box.Row + fieldsRow

	for _, field := range []form.Field{
		{
			Tag: dialog.ControlZone{Index: idControl}, Input: &d.id, Label: signindialog.ClientIDCopy,
			Focused: at == idControl,
		},
		{
			Tag: dialog.ControlZone{Index: secretControl}, Input: &d.secret, Label: signindialog.ClientSecretCopy,
			Focused: at == secretControl,
		},
	} {
		cv.Text(col, row, canvas.Fit(field.Label, width), label, width)
		cv.Mark(col, row, width, 1, field.Tag)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &field, pal)

		row += form.Stride
	}

	form.DrawStatus(cv, col, box.Row+statusRow, width, &d.status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: box.Row + buttons, Width: width, Height: 1}, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: addControl}, Label: signindialog.AddSourceCopy, Kind: form.ButtonPrimary,
			Focused: at == addControl,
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
func (d *Dialog) drawWait(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialogWidth, waitHeight, pal)
	col, width, at := box.Col+dialog.Inset, box.Width-dialog.Insets, d.focus.At
	row := box.Row + pasteRow
	tag := dialog.ControlZone{Index: addressControl}

	signindialog.DrawLinkIntro(cv, &box, signindialog.OpenCopy, authorizeCopy, allowCopy, pal)
	form.DrawStatus(cv, col, box.Row+waitStatusRow, width, &d.status, pal)

	cv.Text(col, row, canvas.Fit(pasteLabelCopy, width), pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, row, width, 1, tag)
	form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
		Tag: tag, Input: &d.address, Label: pasteLabelCopy, Focused: at == addressControl,
	}, pal)

	form.DrawButtonRow(cv, &layout.Rect{
		Col: col, Row: box.Row + waitButtonsRow, Width: width + cancelOverhang, Height: 1,
	}, []form.Button{{
		Tag: dialog.ControlZone{Index: copyControl}, Label: signindialog.CopyLinkCopy, Kind: form.ButtonSecondary,
		Focused: at == copyControl,
	}}, []form.Button{{
		Tag: dialog.ControlZone{Index: waitCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
		Focused: at == waitCancelControl,
	}}, pal)
}

// formButtonsRow returns the row of the form's buttons: right after the status line's row while
// the status line is blank, and below it and two blank rows while it says something.
//
// Returns:
//   - int: the row, counted from the top border.
func (d *Dialog) formButtonsRow() int {
	if d.status.Tone == form.ToneNone {
		return statusRow + 1
	}

	return statusRow + form.StatusToButtons
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) Gaps() []int {
	if d.phase == phaseAuthorize {
		return []int{waitButtonsRow - 1, 1, waitStatusRow + 1, waitButtonsRow + 1}
	}

	return []int{1, fieldsRow - 1, d.formButtonsRow() + 1}
}
