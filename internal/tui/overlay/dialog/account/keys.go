// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/choose"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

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

	if d.options.Showing() {
		return d.answer(d.options.Key(key, &d.focus))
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

// Scroll moves the cursor of the YouTube form's open picker menu a step. Every other step does
// nothing.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Scroll(key string) tea.Cmd {
	if d.ownShows() {
		d.own.Scroll(key)
	}

	return nil
}

// answer adds the option chosen or closes the dialog, as a key or a click on the options asks.
//
// Parameters:
//   - asked: what the key or the click asks.
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) answer(asked choose.Answer) (tea.Cmd, bool) {
	switch asked {
	case choose.Picks:
		return d.choose(d.options.Chosen()), false
	case choose.Closes:
		return nil, true
	default:
		return nil, false
	}
}

// edited takes in a change of the field in focus: a changed address of a kind that waits on a
// code stops the wait for it, and any change clears the status line. In the wait for the
// browser, a change clears only a failure, back to the wait's own line.
func (d *Dialog) edited() {
	if d.paste.Shown() {
		if d.status.Tone == form.ToneFailed {
			d.status = d.paste.Resting(d.pending.Flow())
		}

		return
	}

	at := d.focus.At - d.offset()
	fields := d.formFields()

	if d.waits() && at >= 0 && at < len(fields) && fields[at].Address {
		d.pending.Stop()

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
	case d.pastes() && at == 0:
		return d.paste.Address()
	case d.paste.Shown():
		return nil
	case d.offset() == 1 && at == 0:
		return &d.name
	case at >= d.offset() && at < d.fields():
		return d.inputs.Input(d.formFields()[at-d.offset()].Name)
	default:
		return nil
	}
}

// ownPress makes the call that a key or a click on the kind's own form requests, unless one is in
// flight.
//
// Parameters:
//   - press: what the key or the click requests.
//
// Returns:
//   - tea.Cmd: the call, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) ownPress(press youtube.Press) (tea.Cmd, bool) {
	closed := press.Closed
	if !press.Submit || d.busy {
		return nil, closed
	}

	req := d.own.Submit()
	if req == nil {
		return nil, closed
	}

	if req.Code {
		// The save after the code's approval gives the source the name in the form.
		d.name = form.NewInput(req.Name)

		return d.startWith(req.Method, req.In), closed
	}

	d.busy, d.gen = true, d.gen+1

	if d.mode == modeEdit {
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

		return d.account().Edit(d.gen, req.Name, req.Method, req.In), closed
	}

	d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}

	return d.account().Add(d.gen, req.Method, req.In), closed
}

// press presses the control in focus. Enter in a field moves to the next control, but the last
// field's enter does one of these, as does enter in any field after the first of a kind whose
// enter acts there:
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

	acts := fields - 1
	if d.kind.EnterActs {
		acts = min(acts, 1)
	}

	switch {
	case at < acts:
		d.focus.Next()
	case at >= fields:
		return d.pressButton(at - fields)
	case d.pastes():
		return d.paste.Trade(d.pending.Flow(), &d.status, d.deps.Run, d), false
	case d.shown().Code != nil && !d.renames():
		return d.start(), false
	default:
		return d.pressAction()
	}

	return nil, false
}

// pressButton presses a button by its place after the fields: Cancel and Done close the dialog,
// and the action and the button at the left do what their names say.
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
	case cancelControl, doneControl:
		return nil, true
	case actionControl:
		return d.pressAction()
	default:
		return d.pressLeft(buttons[button])
	}
}

// pressAction presses the action. It does one of these:
//   - in the edit that renames, it renames the source.
//   - for a method that waits on a code, it saves an edit.
//   - for a method that waits for the browser or for the user on a page, it starts the sign-in.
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
	case d.shown().Paste != nil, d.shown().Page != nil:
		return d.start(), false
	default:
		return d.submit(), false
	}
}

// pressLeft presses a button at the left. Link again hands the source over to the dialog that
// signs in to it again. Copy link copies the page a code is entered on, or the page the browser
// opens once the sign-in started. Copy code copies the code as the service gave it, without the
// spacing the code's box adds. The switch opens the next method. Remove asks the target to
// remove what the dialog edits. Test tests the login.
//
// Parameters:
//   - name: the button, by the name the dialog finds its place by.
//
// Returns:
//   - tea.Cmd: the hand-over, the copy or the test, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) pressLeft(name string) (tea.Cmd, bool) {
	switch name {
	case relinkControl:
		key := d.key

		return func() tea.Msg { return ask.AgainMsg{Key: key} }, true
	case copyControl:
		return d.copyLink(), false
	case copyCodeControl:
		return ask.Ask(ask.CopyMsg{Text: d.pending.Code()}), false
	case switchControl:
		d.switchMethod()

		return nil, false
	case removeControl:
		return d.deps.Target.Remove, false
	default:
		return d.test(), false
	}
}

// copyLink copies the page a code is entered on, or the page the browser opens once the sign-in
// that waits for it started.
//
// Returns:
//   - tea.Cmd: the ask to copy, or nil before the sign-in started.
func (d *Dialog) copyLink() tea.Cmd {
	switch {
	case !d.paste.Shown():
		return ask.Ask(ask.CopyMsg{Text: d.shown().Code.Link})
	case d.pending.Flow() == nil:
		return nil
	default:
		return ask.Ask(ask.CopyMsg{Text: d.paste.Prompt().URL})
	}
}

// switchMethod opens the kind's next method. The wait for a code stops, and the secrets the new
// method does not ask for are wiped. The focus goes to the first field the new method adds, or to
// its first field.
func (d *Dialog) switchMethod() {
	d.pending.Stop()

	before := d.shown().Fields

	d.gen++

	d.busy, d.method = false, (d.method+1)%len(d.kind.Methods)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	after := d.shown().Fields
	focus := 0

	for i, field := range after {
		if !slices.ContainsFunc(before, func(was kind.Field) bool { return was.Name == field.Name }) {
			focus = i

			break
		}
	}

	d.inputs.WipeHidden(after)

	d.focus = form.Focus{At: d.offset() + focus, Count: d.controls()}
}

// waits reports whether any method of the kind waits on a code.
//
// Returns:
//   - bool: whether one does.
func (d *Dialog) waits() bool {
	return slices.ContainsFunc(d.kind.Methods, func(method kind.Method) bool { return method.Code != nil })
}
