// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Copy of a test that connected, from the flow boards and in their voice.
const (
	// loggedInCopy starts the status line of a login that worked.
	loggedInCopy = "Connected"
	// albumsCopy follows a server's album count.
	albumsCopy = " albums"
	// albumCopy follows a count of one album.
	albumCopy = " album"
)

// Draw draws the dialog in the middle of area: an edit's Name, the kind's fields with its
// secrets masked, the status line, Test at the left, and Cancel and the action at the right. In
// an edit, a kept field reads unchanged in text-dim while it is empty and away from the focus. A
// plain http address outside a private network gets a dim warning under its field once the field
// loses focus. A click on a field or its label focuses it, and a click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialog.FormWidth, form.Height(d.fields()), pal)
	at, offset := d.focus.At, d.offset()

	shown := make([]form.Field, 0, d.fields())
	if d.mode == modeEdit {
		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: &d.name, Label: form.NameCopy, Focused: at == 0,
		})
	}

	for i, field := range d.kind.Fields {
		control := offset + i

		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: &d.inputs[i], Label: field.Label,
			Focused: at == control,
		})
	}

	form.Draw(cv, &box, shown, &d.status, []form.Button{d.button(TestControl, signindialog.TestCopy,
		form.ButtonSecondary)}, []form.Button{
		d.button(CancelControl, dialog.CancelCopy, form.ButtonPlain), d.button(ActionControl, d.action,
			form.ButtonPrimary),
	}, pal)

	d.drawNotes(cv, &box, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *Dialog) Gaps() []int {
	return form.Gaps(d.fields())
}

// button returns one of the dialog's buttons.
//
// Parameters:
//   - name: the button, as [Dialog.Control] names it.
//   - label: what the button reads.
//   - kind: how the button draws.
//
// Returns:
//   - form.Button: the button.
func (d *Dialog) button(name, label string, kind form.ButtonKind) form.Button {
	at := d.Control(name)

	return form.Button{Tag: dialog.ControlZone{Index: at}, Label: label, Kind: kind, Focused: d.focus.At == at}
}

// drawNotes draws what reads under the fields away from the focus: unchanged under an edit's
// empty kept fields, then the warning under a plain http address outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawNotes(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	at, offset := d.focus.At, d.offset()

	for i, field := range d.kind.Fields {
		control := offset + i
		if d.mode == modeEdit && field.Kept && at != control && d.inputs[i].Empty() {
			form.DrawUnchanged(cv, box, control, pal)
		}
	}

	for i, field := range d.kind.Fields {
		control := offset + i
		if field.Address && at != control && httpx.PlainPublic(d.inputs[i].Text()) {
			form.DrawPlainWarning(cv, box, control, pal)
		}
	}
}

// loginStatus returns the status line of a test: the service's summary and its album count after
// Connected, such as "Connected · Navidrome 0.58 · 2,104 albums", or why the login failed.
//
// Parameters:
//   - err: the test's failure, or nil.
//   - found: what the login found.
//
// Returns:
//   - form.Status: the status line.
func loginStatus(err error, found *signin.Result) form.Status {
	if err != nil {
		return status.Failed(err)
	}

	text := loggedInCopy + style.Separator + found.Summary

	switch {
	case found.Albums == 1:
		text += style.Separator + format.Thousands(found.Albums) + albumCopy
	case found.Albums >= 0:
		text += style.Separator + format.Thousands(found.Albums) + albumsCopy
	default:
		// The service does not count its albums.
	}

	return form.Status{Text: text, Tone: form.ToneDone}
}
