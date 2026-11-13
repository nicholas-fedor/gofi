// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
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

	if d.shown().Code != nil && !d.renames() {
		d.drawCode(cv, &rect, pal)
	} else {
		d.drawForm(cv, &rect, pal)
	}

	d.drawNotes(cv, &rect, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them, or as the kind's own form, a code that shows
//     alone, the wait for the browser or a form under a header leaves them.
func (d *Dialog) Gaps() []int {
	switch {
	case d.ownShows():
		return d.own.Gaps()
	case d.alone():
		return d.aloneGaps()
	case d.paste.shown:
		return pasteGaps()
	case d.headerShows():
		return d.headerGaps()
	default:
		return form.Gaps(d.rows())
	}
}

// drawInPlace draws what shows in place of the fields, when anything does: the kind's own form,
// the options the approval offers, a code that shows alone, the wait for the browser, or a form
// under a header.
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
	case d.ownShows():
		d.own.Draw(cv, area, d.title, pal)
	case d.choices != nil:
		d.drawChoices(cv, area, pal)
	case d.alone():
		d.drawAlone(cv, area, pal)
	case d.paste.shown:
		d.drawPaste(cv, area, pal)
	case d.headerShows():
		d.drawHeader(cv, area, pal)
	default:
		return false
	}

	return true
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

// drawForm draws a method whose fields sign in at once: the form of its fields, after an edit's
// Name, with Test, the switch or both at the left, and Cancel and the action at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawForm(cv *canvas.Canvas, rect *layout.Rect, pal *style.Palette) {
	at, offset := d.focus.At, d.offset()

	shown := make([]form.Field, 0, d.rows())
	if d.mode == modeEdit {
		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: &d.name, Label: form.NameCopy, Focused: at == 0,
		})
	}

	for i, field := range d.formFields() {
		control := offset + i

		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: d.input(field.Name), Label: field.Label,
			Focused: at == control,
		})
	}

	// A method with fewer fields than the kind's box has room for leaves the rest blank.
	for len(shown) < d.rows() {
		shown = append(shown, form.Field{Tag: nil, Input: nil, Label: "", Focused: false})
	}

	form.Draw(cv, rect, shown, &d.status, d.leftButtons(), d.rightButtons(), pal)
}

// drawCode draws a method that waits on a code. It draws an edit's Name and the method's fields.
// It draws the code's label and box once the service gave a code. The status line goes on the row
// the board puts it. The switch shows at the left, and Cancel and an edit's Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawCode(cv *canvas.Canvas, rect *layout.Rect, pal *style.Palette) {
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	label := pal.Style(theme.TextMuted, theme.Surface, false)
	at, offset, code := d.focus.At, d.offset(), d.shown().Code
	shift := offset * form.Stride

	if d.mode == modeEdit {
		cv.Text(col, rect.Row+form.Top, form.NameCopy, label, width)
		cv.Mark(col, rect.Row+form.Top, width, 1, dialog.ControlZone{Index: 0})
		form.DrawField(cv, &layout.Rect{Col: col, Row: rect.Row + form.Top + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: &d.name, Label: form.NameCopy, Focused: at == 0,
		}, pal)
	}

	for i, field := range d.shown().Fields {
		row, control := rect.Row+form.Top+shift+i*form.Stride, offset+i

		cv.Text(col, row, field.Label, label, width)
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: d.input(field.Name), Label: field.Label,
			Focused: at == control,
		}, pal)
	}

	if d.code != "" {
		cv.Text(col, rect.Row+code.LabelRow+shift, code.Label, label, width)
		signindialog.DrawCode(cv, rect, rect.Row+code.LabelRow+1+shift, d.code, pal)
	}

	shown := d.shownStatus()

	form.DrawStatus(cv, col, rect.Row+code.StatusRow+shift, width, &shown, pal)

	buttons := layout.Rect{
		Col: col, Row: rect.Row + code.StatusRow + shift + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons, d.leftButtons(), d.rightButtons(), pal)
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
		case RelinkControl:
			label = d.kind.Relink
		case CopyControl:
			label = signindialog.CopyLinkCopy
		case SwitchControl:
			label = d.shown().Switch
		default:
			label = caption.TestCopy
		}

		left = append(left, d.button(name, label, form.ButtonSecondary))
	}

	return left
}

// rightButtons returns the buttons at the right: Cancel, and the action when the dialog shows it.
//
// Returns:
//   - []form.Button: the buttons.
func (d *Dialog) rightButtons() []form.Button {
	right := []form.Button{d.button(CancelControl, box.CancelCopy, form.ButtonPlain)}
	if _, shown := d.buttonAt(ActionControl); shown {
		right = append(right, d.button(ActionControl, d.action, form.ButtonPrimary))
	}

	return right
}

// rows returns how many fields the dialog's box is sized for: the kind's, or the shown method's
// when it says none, after an edit's Name.
//
// Returns:
//   - int: the count.
func (d *Dialog) rows() int {
	return d.offset() + max(d.kind.Rows, len(d.formFields()))
}

// drawNotes draws what reads under the fields away from the focus: unchanged under an edit's
// empty kept fields that keep the stored secret, then the warning under a plain http address
// outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawNotes(cv *canvas.Canvas, rect *layout.Rect, pal *style.Palette) {
	at, offset, fields := d.focus.At, d.offset(), d.formFields()

	for i, field := range fields {
		control := offset + i
		if d.rule(field.Name).Kept && d.keepsStored() && at != control && d.input(field.Name).Empty() {
			form.DrawUnchanged(cv, rect, control, pal)
		}
	}

	for i, field := range fields {
		control := offset + i
		if field.Address && at != control && httpx.PlainPublic(d.input(field.Name).Text()) {
			form.DrawPlainWarning(cv, rect, control, pal)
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
