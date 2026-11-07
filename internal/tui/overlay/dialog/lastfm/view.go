// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Layout of the Link Last.fm dialog's steps after the form, from their boards.
const (
	// formFields is how many fields the form asks for.
	formFields = 2
	// waitHeight is the dialog's height while the sign-in waits, borders included.
	waitHeight = 9
	// waitStatusRow is the row of the status line while the sign-in waits.
	waitStatusRow = 4
	// waitButtonsRow is the row of Copy link and Cancel.
	waitButtonsRow = 6
	// doneHeight is the dialog's height once the sign-in is done, borders included.
	doneHeight = 7
	// doneButtonRow is the row of Done.
	doneButtonRow = 4
)

// Draw draws the dialog's step in the middle of area: the form, the wait or the account linked.
// While the sign-in waits, the step shows the page where the user allows gofi.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	switch d.phase {
	case waitingPhase:
		d.drawWaiting(cv, area, pal)
	case donePhase:
		rect := box.DrawBox(cv, area, title, signin.LinkWidth, doneHeight, pal)
		col, width := rect.Col+box.Inset, rect.Width-box.Insets

		form.DrawStatus(cv, col, rect.Row+form.Top, width, &d.status, pal)
		form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + doneButtonRow, Width: width, Height: 1}, nil,
			[]form.Button{{
				Tag: dialog.ControlZone{Index: 0}, Label: doneCopy, Kind: form.ButtonPrimary, Focused: d.focus.At == 0,
			}}, pal)
	case formPhase:
		d.drawForm(cv, area, pal)
	default:
		d.drawForm(cv, area, pal)
	}
}

// drawForm draws the form. It shows the line that names the page that creates an API account
// and the masked API key and Shared secret fields. Then come the status line and Cancel and
// Continue.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawForm(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, signin.LinkWidth, signin.LinkFormHeight(formFields), pal)
	at := d.focus.At

	signin.DrawLinkIntro(cv, &rect, accountLeadCopy, accountPageCopy, "", pal)
	signin.DrawLinkForm(cv, &rect, []form.Field{
		{
			Tag: dialog.ControlZone{Index: keyControl}, Input: &d.apiKey, Label: apiKeyCopy,
			Focused: at == keyControl,
		},
		{
			Tag: dialog.ControlZone{Index: secretControl}, Input: &d.secret, Label: sharedSecretCopy,
			Focused: at == secretControl,
		},
	}, &d.status, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: continueControl}, Label: box.ContinueCopy, Kind: form.ButtonPrimary,
			Focused: at == continueControl,
		},
	}, pal)
}

// drawWaiting draws the step that waits for the user. It shows the line that names the page
// where the user allows gofi and the status line. Copy link sits at the left and Cancel at the
// right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawWaiting(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, signin.LinkWidth, waitHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	signin.DrawLinkIntro(cv, &rect, signin.OpenCopy, authPageCopy, allowCopy, pal)
	form.DrawStatus(cv, col, rect.Row+waitStatusRow, width, &d.status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + waitButtonsRow, Width: width, Height: 1},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: copyControl}, Label: signin.CopyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == copyControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: waitCancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == waitCancelControl,
		}}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out, for the step
// it shows.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) Gaps() []int {
	switch d.phase {
	case waitingPhase:
		return []int{waitButtonsRow - 1, 1, form.Top + 1, waitButtonsRow + 1}
	case donePhase:
		return []int{doneButtonRow - 1, 1, doneButtonRow + 1}
	case formPhase:
		return signin.LinkFormGaps(formFields)
	default:
		return signin.LinkFormGaps(formFields)
	}
}
