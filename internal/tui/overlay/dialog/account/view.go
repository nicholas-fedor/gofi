// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/choose"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/fields"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/paste"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Copy of a test that connected, from the flow boards and in their voice.
const (
	// loggedInCopy starts the status line of a login that worked.
	loggedInCopy = "Connected"
	// albumsCopy follows a server's album count.
	albumsCopy = " albums"
	// albumCopy follows a count of one album.
	albumCopy = " album"
	// doneCopy is the button that closes the dialog once it shows the account a link linked.
	doneCopy = "Done"
)

// Draw draws the dialog in the middle of area. It draws an edit's Name and the shown method's
// fields with its secrets masked, leaving blank the room of fields the kind's other methods have.
// Below them come the status line, Test, the switch to the next method or both at the left, and
// Cancel and the action at the right. A method that waits on a code shows its code in a box under
// its fields once the service gave one, and the action only in an edit, as Save. In an edit on the
// method the source signs in with, a kept field reads unchanged in text-dim while it is empty and
// away from the focus. A plain http address outside a private network gets a dim warning under its field once
// the field loses focus. A click on a field or its label focuses it, and a click on a button
// presses it. A kind with a form of its own shows that form until the code it asked for shows
// alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.drawInPlace(cv, area, pal) {
		return
	}

	width := d.kind.Width
	if width == 0 || d.mode == modeEdit {
		width = box.FormWidth
	}

	rect := box.DrawBox(cv, area, d.title, width, form.Height(d.rows()), pal)

	look := d.look()

	if d.shown().Code != nil && !d.renames() {
		code.Draw(cv, &rect, &look, d.pending.Code(), pal)
	} else {
		d.inputs.Draw(cv, &rect, &look, pal)
	}

	d.inputs.DrawNotes(cv, &rect, &look, d.keeping(), pal)
}

// DrawOver draws what the kind's own form draws over the dialog's box, such as its open menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - shown: the dialog's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *Dialog) DrawOver(cv *canvas.Canvas, area, shown *layout.Rect, pal *style.Palette) {
	if d.ownShows() {
		d.own.DrawOver(cv, area, shown, pal)
	}
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them, or as the account a link linked, the kind's own
//     form, a code that shows alone, a wait or a form under a header or an intro line leaves them.
func (d *Dialog) Gaps() []int {
	switch {
	case d.linked:
		return link.LinkedGaps()
	case d.ownShows():
		return d.own.Gaps()
	case d.alone():
		return d.aloneGaps()
	case d.pastes():
		return paste.Gaps()
	case d.paste.Shown():
		return paste.PageGaps()
	case d.headerShows():
		return fields.HeaderGaps(len(d.formFields()), &d.status)
	case d.introShows():
		return signindialog.LinkFormGaps(len(d.formFields()))
	default:
		return form.Gaps(d.rows())
	}
}

// aloneGaps returns the blank rows of a code that shows alone, or of the options its approval
// offers in its place, in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [code.Gaps] gives them.
func (d *Dialog) aloneGaps() []int {
	shown := d.shown().Code
	if d.options.Showing() {
		return code.Gaps(d.options.StatusRow(shown), choose.ChoicesRow+d.options.Count())
	}

	return code.Gaps(shown.StatusRow, shown.LabelRow+1+signindialog.CodeRows)
}

// drawInPlace draws what shows in place of the fields, when anything does: the account a link
// linked, the kind's own form, the options the approval offers, a code that shows alone, the wait
// for the browser or for the user on a page, or a form under a header or an intro line.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
//
// Returns:
//   - bool: whether something showed in place of the fields.
func (d *Dialog) drawInPlace(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) bool {
	switch {
	case d.linked:
		look := d.look()

		link.DrawLinked(cv, area, &look, pal)
	case d.ownShows():
		d.own.Draw(cv, area, d.title, pal)
	case d.options.Showing():
		look := d.look()

		d.options.Draw(cv, area, &look, pal)
	case d.alone():
		look := d.look()

		d.pending.DrawAlone(cv, area, &look, pal)
	case d.pastes():
		look := d.look()

		d.paste.Draw(cv, area, &look, pal)
	case d.paste.Shown():
		look := d.look()

		paste.DrawPage(cv, area, &look, pal)
	case d.headerShows():
		look := d.look()

		d.inputs.DrawHeader(cv, area, d.kind.Header, &look, pal)
	case d.introShows():
		look := d.look()

		d.inputs.DrawIntro(cv, area, d.kind.Intro, &look, pal)
	default:
		return false
	}

	return true
}

// button returns one of the dialog's buttons.
//
// Parameters:
//   - name: the button, by the name the dialog finds its place by.
//   - label: what the button reads.
//   - drawn: how the button draws.
//
// Returns:
//   - form.Button: the button.
func (d *Dialog) button(name, label string, drawn form.ButtonKind) form.Button {
	at := d.control(name)

	return form.Button{Tag: dialog.ControlZone{Index: at}, Label: label, Kind: drawn, Focused: d.focus.At == at}
}

// leftButtons returns the buttons at the left, as their names read, or none.
//
// Returns:
//   - []form.Button: the buttons, or nil.
func (d *Dialog) leftButtons() []form.Button {
	names := d.leftNames()
	left := make([]form.Button, 0, len(names))

	for _, name := range names {
		var label string

		switch name {
		case relinkControl:
			label = d.kind.Relink
		case copyControl:
			label = signindialog.CopyLinkCopy
		case copyCodeControl:
			label = signindialog.CopyCodeCopy
		case switchControl:
			label = d.shown().Switch
		case removeControl:
			label = box.RemoveCopy
		default:
			label = caption.TestCopy
		}

		left = append(left, d.button(name, label, form.ButtonSecondary))
	}

	return left
}

// rightButtons returns the buttons at the right: Cancel, and the action when the dialog shows it,
// or Done once the dialog shows the account a link linked.
//
// Returns:
//   - []form.Button: the buttons.
func (d *Dialog) rightButtons() []form.Button {
	if d.linked {
		return []form.Button{d.button(doneControl, doneCopy, form.ButtonPrimary)}
	}

	right := []form.Button{d.button(cancelControl, box.CancelCopy, form.ButtonPlain)}
	if _, shown := d.buttonAt(actionControl); shown {
		right = append(right, d.button(actionControl, d.action, form.ButtonPrimary))
	}

	return right
}

// rows returns how many rows of fields the dialog's box is sized for: the kind's, or the shown
// method's when it says none, after an edit's Name.
//
// Returns:
//   - int: the count.
func (d *Dialog) rows() int {
	return d.offset() + max(d.kind.Rows, fields.Rows(d.formFields()))
}

// headerShows reports whether the dialog draws its form under the kind's header, which only an
// add or a sign-in of a kind with one does.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) headerShows() bool {
	return d.kind.Header != nil && d.mode != modeEdit
}

// introShows reports whether the dialog draws its form under the kind's intro line, which only an
// add or a sign-in of a kind with one does.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) introShows() bool {
	return d.kind.Intro != nil && d.mode != modeEdit
}

// look returns how the dialog shows, as its steps draw it.
//
// Returns:
//   - kind.Look: the look.
func (d *Dialog) look() kind.Look {
	look := kind.Look{
		Method: d.shown(), Name: nil, Input: d.inputs.Input, Status: d.status, Title: d.title,
		Fields: d.formFields(), Left: d.leftButtons(), Right: d.rightButtons(), Offset: d.offset(), Rows: d.rows(),
		Width: d.kind.Width, Focus: d.focus.At,
	}
	if d.mode == modeEdit {
		look.Name = &d.name
	}

	if shown := d.shown().Code; shown != nil {
		look.Status = d.pending.Status(d.status, shown.Waiting)
	}

	return look
}

// keeping returns the sign-in names of the shown fields that keep the stored secret while they are
// empty: the kept fields of an edit on the method the source signs in with, or of an edit that
// does not know that method.
//
// Returns:
//   - []string: the names, or nil.
func (d *Dialog) keeping() []string {
	if !d.keepsStored() {
		return nil
	}

	var names []string

	for _, field := range d.formFields() {
		if d.rule(field.Name).Kept {
			names = append(names, field.Name)
		}
	}

	return names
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
