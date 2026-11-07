// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if d.ownShows() {
		return d.ownPress(d.own.Click(at))
	}

	if d.choices != nil {
		if at < 0 || at >= d.focus.Count {
			return nil, false
		}

		d.focus.At = at

		return d.choosePress()
	}

	if at < 0 || at >= d.controls() {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Key handles a key press. Tab, shift+tab and the up and down arrows move the focus. Enter
// presses the button in focus or moves on from a field. The last field's enter starts the
// dialog's action or the shown method's wait on a code. Esc closes the dialog, as Cancel does.
// Every other key edits the field in focus, and an address that changes stops the wait for its
// code.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) Key(key, text string) (tea.Cmd, bool) {
	if d.ownShows() {
		return d.ownPress(d.own.Key(key, text))
	}

	if d.choices != nil {
		return d.chooseKey(key)
	}

	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.edited()
		}

		return nil, false
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(text string) tea.Cmd {
	if d.ownShows() {
		d.own.Paste(text)

		return nil
	}

	field := d.field()
	if field != nil {
		field.Insert(text)
		d.edited()
	}

	return nil
}

// edited takes in a change of the field in focus: a changed address of a kind that waits on a
// code stops the wait for it, and any change clears the status line. In the wait for the
// browser, a change clears only a failure, back to the wait's own line.
func (d *Dialog) edited() {
	if d.paste.shown {
		if d.status.Tone == form.ToneFailed {
			d.status = d.pasteResting()
		}

		return
	}

	at := d.focus.At - d.offset()
	fields := d.formFields()

	if d.waits() && at >= 0 && at < len(fields) && fields[at].Address {
		d.stopWait()

		d.gen++
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *Dialog) field() *form.Input {
	at := d.focus.At

	switch {
	case d.paste.shown && at == 0:
		return &d.paste.address
	case d.paste.shown:
		return nil
	case d.offset() == 1 && at == 0:
		return &d.name
	case at >= d.offset() && at < d.fields():
		return d.input(d.formFields()[at-d.offset()].Name)
	default:
		return nil
	}
}

// press presses the control in focus. Enter in a field moves to the next control, but the last
// field's enter does one of these:
//   - in the wait for the browser, it pastes the browser's address.
//   - for a method that waits on a code, it starts the wait.
//   - otherwise it does what the action button does.
//
// A button presses as its name says.
//
// Returns:
//   - tea.Cmd: the test, the paste, the start or the dialog's action, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) press() (tea.Cmd, bool) {
	at, fields := d.focus.At, d.fields()

	switch {
	case at < fields-1:
		d.focus.Next()
	case at == fields-1 && d.paste.shown:
		return d.pasteAddress(), false
	case at == fields-1 && d.shown().Code != nil && !d.renames():
		return d.start(), false
	case at == fields-1:
		return d.pressAction()
	default:
		return d.pressButton(at - fields)
	}

	return nil, false
}

// pressButton presses a button by its place after the fields: Cancel closes the dialog, and the
// action and the button at the left do what their names say.
//
// Parameters:
//   - button: the button's place after the fields.
//
// Returns:
//   - tea.Cmd: the command the button starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressButton(button int) (tea.Cmd, bool) {
	buttons := d.buttons()
	if button < 0 || button >= len(buttons) {
		return nil, false
	}

	switch buttons[button] {
	case CancelControl:
		return nil, true
	case ActionControl:
		return d.pressAction()
	default:
		return d.pressLeft(buttons[button])
	}
}

// pressAction presses the action. It does one of these:
//   - in the edit that renames, it renames the source.
//   - for a method that waits on a code, it saves an edit.
//   - for a method that waits for the browser, it starts the sign-in.
//   - otherwise it submits.
//
// Returns:
//   - tea.Cmd: the command the action starts, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressAction() (tea.Cmd, bool) {
	switch {
	case d.renames():
		return d.rename()
	case d.shown().Code != nil:
		return d.save(), false
	case d.shown().Paste != nil:
		return d.start(), false
	default:
		return d.submit(), false
	}
}

// pressLeft presses a button at the left. Link again hands the source over to the dialog that
// signs in to it again. Copy link copies the page a code is entered on, or the page the browser
// opens once the sign-in started. The switch opens the next method. Test tests the login.
//
// Parameters:
//   - name: the button, as [Dialog.Control] takes it.
//
// Returns:
//   - tea.Cmd: the hand-over, the copy or the test, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressLeft(name string) (tea.Cmd, bool) {
	switch name {
	case RelinkControl:
		key := d.key

		return func() tea.Msg { return signindialog.AgainMsg{Key: key} }, true
	case CopyControl:
		return d.copyLink(), false
	case SwitchControl:
		d.switchMethod()

		return nil, false
	default:
		return d.test(), false
	}
}

// copyLink copies the page a code is entered on, or the page the browser opens once the sign-in
// that waits for it started.
//
// Returns:
//   - tea.Cmd: the copy, or nil before the sign-in started.
func (d *Dialog) copyLink() tea.Cmd {
	switch {
	case !d.paste.shown:
		return tea.SetClipboard(d.shown().Code.Link)
	case d.flow == nil:
		return nil
	default:
		return tea.SetClipboard(d.paste.prompt.URL)
	}
}

// switchMethod opens the kind's next method. The wait for a code stops, and the secrets the new
// method does not ask for are wiped. The focus goes to the first field the new method adds, or to
// its first field.
func (d *Dialog) switchMethod() {
	d.stopWait()

	before := d.shown().Fields

	d.gen++

	d.busy, d.method = false, (d.method+1)%len(d.kind.Methods)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	after := d.shown().Fields
	focus := 0

	for i, field := range after {
		if !slices.ContainsFunc(before, func(was Field) bool { return was.Name == field.Name }) {
			focus = i

			break
		}
	}

	for i, field := range d.kind.fields() {
		if field.Secret && !slices.ContainsFunc(after, func(now Field) bool { return now.Name == field.Name }) {
			d.inputs[i].Wipe()
		}
	}

	d.focus = form.Focus{At: d.offset() + focus, Count: d.controls()}
}

// waits reports whether any method of the kind waits on a code.
//
// Returns:
//   - bool: whether one does.
func (d *Dialog) waits() bool {
	return slices.ContainsFunc(d.kind.Methods, func(method Method) bool { return method.Code != nil })
}
