// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// jellyfinDialog is the Add Jellyfin dialog: the server's address and its Quick Connect code,
// which the user approves in Jellyfin, or a user and password in its password mode. It signs in
// to a server already added the same way. The wait for approval stops when the dialog closes or
// the address changes, and a password stays in its field only until the login takes it.
//
// A jellyfinDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type jellyfinDialog struct {
	// parent is the context the wait for approval derives from.
	parent context.Context //nolint:containedctx // The wait stops on its own when the dialog closes.
	// adder signs in to the server and adds it.
	adder JellyfinAdder
	// editor saves the edit of a server already added, or is nil for the Add and sign-in dialogs.
	editor SourceEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// qc is the Quick Connect sign-in whose code shows, or nil.
	qc *jellyfin.QuickConnect
	// relink is the key of the server the dialog signs in to again, or "" for a new server.
	relink string
	// editing is the key of the server the dialog edits, or "" outside an edit.
	editing string
	// signedIn is the user an edit's stored token belongs to, or "" outside an edit.
	signedIn string
	// title is the dialog's title.
	title string
	// action names the button of the password mode that adds the server or signs in to it.
	action string
	// status is the status line.
	status form.Status
	// name is the server's name, which only an edit asks for.
	name form.Input
	// url is the server address.
	url form.Input
	// user is the account name of the password mode.
	user form.Input
	// password is the account's password in the password mode, masked.
	password form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// withPassword reports whether the dialog asks for a password rather than showing a code.
	withPassword bool
	// busy reports whether a start or a password login is in flight.
	busy bool
}

// jellyfinDeps is what [newJellyfinDialog] builds the dialog from.
type jellyfinDeps struct {
	// parent is the context the wait for approval derives from.
	parent context.Context //nolint:containedctx // The dialog's waits derive from the model's lifetime.
	// adder signs in to the server and adds it.
	adder JellyfinAdder
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// src is the server to sign in to again, or nil for a new server.
	src *Source
	// details is that server's address and user.
	details serverDetails
}

// jellyfinStartedMsg delivers the outcome of starting a Quick Connect sign-in.
type jellyfinStartedMsg struct {
	// err is the failure, or nil.
	err error
	// qc is the sign-in.
	qc *jellyfin.QuickConnect
	// owner is the dialog that asked.
	owner *jellyfinDialog
	// gen is the call's number.
	gen uint64
}

// Controls of the Add Jellyfin dialog, in focus order. The Quick Connect mode has the address,
// Use password and Cancel. The password mode has the address, the user and the password, then
// Quick Connect, Cancel and the add.
const (
	// jellyfinURLControl is the Server URL field.
	jellyfinURLControl = 0
	// jellyfinUsePasswordControl is the Use password button of the Quick Connect mode.
	jellyfinUsePasswordControl = 1
	// jellyfinQuickCancelControl is the Cancel button of the Quick Connect mode.
	jellyfinQuickCancelControl = 2
	// jellyfinQuickControls is how many controls the Quick Connect mode has.
	jellyfinQuickControls = 3
	// jellyfinUserControl is the Username field of the password mode.
	jellyfinUserControl = 1
	// jellyfinPasswordControl is the Password field of the password mode.
	jellyfinPasswordControl = 2
	// jellyfinQuickConnectControl is the Quick Connect button of the password mode.
	jellyfinQuickConnectControl = 3
	// jellyfinCancelControl is the Cancel button of the password mode.
	jellyfinCancelControl = 4
	// jellyfinAddControl is the add button of the password mode.
	jellyfinAddControl = 5
	// jellyfinPasswordControls is how many controls the password mode has.
	jellyfinPasswordControls = 6
	// jellyfinNameControl is the Name field of an edit, before the address.
	jellyfinNameControl = -1
	// jellyfinQuickSaveControl is the Save button of an edit's Quick Connect mode, after Cancel.
	jellyfinQuickSaveControl = 3
)

// Copy of the Add Jellyfin dialog, from its board and in its voice.
const (
	// jellyfinTitle is the dialog's title.
	jellyfinTitle = "Add Jellyfin"
	// quickConnectCodeCopy labels the code.
	quickConnectCodeCopy = "Quick Connect code"
	// jellyfinWaitingCopy is the status line while the code waits for approval.
	jellyfinWaitingCopy = "Waiting for approval in Jellyfin"
	// usePasswordCopy switches to the password mode.
	usePasswordCopy = "Use password"
	// quickConnectCopy switches back to the Quick Connect mode.
	quickConnectCopy = "Quick Connect"
)

// newJellyfinDialog returns the dialog in its Quick Connect mode with the focus on the address:
// empty for a new server, or filled in for one to sign in to again.
//
// Parameters:
//   - deps: the adder, how to run its calls, and the server to sign in to again, if any.
//
// Returns:
//   - *jellyfinDialog: the dialog.
func newJellyfinDialog(deps *jellyfinDeps) *jellyfinDialog {
	dialog := &jellyfinDialog{
		parent: deps.parent, adder: deps.adder, editor: nil, run: deps.run, cancel: nil, qc: nil,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), url: form.NewInput(""),
		user: form.NewInput(""), password: form.NewMaskedInput(), relink: "", editing: "", signedIn: "",
		title:  jellyfinTitle,
		action: addSourceCopy,
		focus:  form.Focus{At: jellyfinURLControl, Count: jellyfinQuickControls}, gen: 0, withPassword: false,
		busy: false,
	}

	if deps.src != nil {
		dialog.relink, dialog.title, dialog.action = deps.src.Key, signInDialogTitle(deps.src.Name), signInButtonCopy
		dialog.url, dialog.user = form.NewInput(deps.details.url), form.NewInput(deps.details.user)
	}

	return dialog
}

// Key handles a key press: the focus keys, enter on the control in focus, and esc to close.
// Enter in the address starts Quick Connect, and in the password mode moves on from a field,
// with the Password field's enter logging in. An address that changes stops the wait for its
// code. Every other key edits the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *jellyfinDialog) Key(key, text string) (tea.Cmd, bool) {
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
			d.edited(field)
		}

		return nil, false
	}
}

// Land takes in the outcome of the dialog's calls: a started sign-in, whose code then waits
// for approval, and the server added, signed in to or edited. An outcome the dialog no longer waits
// for is dropped, and so is a wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait for approval, or nil.
//   - bool: whether the dialog closed, because the server was added or signed in to.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *jellyfinDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case jellyfinStartedMsg:
		d.busy = false

		if msg.err != nil {
			d.status = failedStatus(msg.err)

			return nil, false, true
		}

		return d.wait(msg.qc), false, true
	case serverAddedMsg:
		d.busy = false

		return nil, d.added(msg.err), true
	case sourceEditedMsg:
		d.busy = false

		return nil, d.added(msg.err), true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *jellyfinDialog) Paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.Insert(text)
		d.edited(field)
	}

	return nil
}

// Release stops the wait for approval and wipes the password, as the dialog closes.
func (d *jellyfinDialog) Release() {
	d.stopWait()
	d.password.Wipe()
}

// edited takes in a change of a field: a changed address stops the wait for its code, and any
// change clears the status line.
//
// Parameters:
//   - field: the field that changed.
func (d *jellyfinDialog) edited(field *form.Input) {
	if field == &d.url {
		d.stopWait()

		d.gen++
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *jellyfinDialog) field() *form.Input {
	switch {
	case d.at() == jellyfinNameControl:
		return &d.name
	case d.at() == jellyfinURLControl:
		return &d.url
	case d.withPassword && d.at() == jellyfinUserControl:
		return &d.user
	case d.withPassword && d.at() == jellyfinPasswordControl:
		return &d.password
	default:
		return nil
	}
}

// press presses the control in focus: enter in the name moves on, enter in the address starts
// Quick Connect, Use password switches to the password mode, Cancel closes the dialog, and an
// edit's Save saves it.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *jellyfinDialog) press() (tea.Cmd, bool) {
	if d.withPassword {
		return d.pressPassword()
	}

	switch d.at() {
	case jellyfinNameControl:
		d.focus.Next()
	case jellyfinURLControl:
		return d.start(), false
	case jellyfinUsePasswordControl:
		d.switchMode()
	case jellyfinQuickCancelControl:
		return nil, true
	case jellyfinQuickSaveControl:
		return d.save(), false
	default:
		// Every control is listed above.
	}

	return nil, false
}

// pressPassword presses the control in focus in the password mode: enter in the address or the
// user moves on, enter in the password or on the add logs in, Quick Connect goes back to the
// code, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the login, or nil.
//   - bool: whether the dialog closed.
func (d *jellyfinDialog) pressPassword() (tea.Cmd, bool) {
	switch d.at() {
	case jellyfinNameControl, jellyfinURLControl, jellyfinUserControl:
		d.focus.Next()
	case jellyfinPasswordControl, jellyfinAddControl:
		return d.login(), false
	case jellyfinQuickConnectControl:
		d.switchMode()
	case jellyfinCancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// switchMode switches between the Quick Connect and password modes, stopping the wait for a
// code and putting the focus on the first control the new mode adds.
func (d *jellyfinDialog) switchMode() {
	d.stopWait()

	d.gen++

	d.busy, d.withPassword = false, !d.withPassword
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	if d.withPassword {
		d.focus = d.ring(jellyfinUserControl)

		return
	}

	d.password.Wipe()

	d.focus = d.ring(jellyfinURLControl)
}
