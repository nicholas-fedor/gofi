// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// subsonicDialog is the Add Navidrome / Subsonic dialog: the server's address, user and
// password, the outcome of the last test or add, and the control in focus. The password stays
// in its field only until the add takes it.
//
// A subsonicDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type subsonicDialog struct {
	// adder logs in to the server and adds it.
	adder ServerAdder
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// relink is the key of the server the dialog signs in to again, or "" for a new server.
	relink string
	// title is the dialog's title.
	title string
	// action names the button that adds the server or signs in to it.
	action string
	// status is the status line.
	status form.Status
	// url is the server address.
	url form.Input
	// user is the account name.
	user form.Input
	// password is the account's password, masked.
	password form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// adding reports whether an add is in flight.
	adding bool
}

// subsonicForm is what the dialog's fields hold, taken for one call.
type subsonicForm struct {
	// password is the account's password.
	password secrets.Secret
	// url is the server address.
	url string
	// user is the account name.
	user string
}

// subsonicTestedMsg delivers the outcome of testing a Subsonic login.
type subsonicTestedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// login is what the server reported.
	login subsonic.Login
	// gen is the call's number.
	gen uint64
}

// Controls of the Add Navidrome / Subsonic dialog, in focus order.
const (
	// subsonicURLControl is the Server URL field.
	subsonicURLControl = iota
	// subsonicUserControl is the Username field.
	subsonicUserControl
	// subsonicPasswordControl is the Password field.
	subsonicPasswordControl
	// subsonicTestControl is the Test button.
	subsonicTestControl
	// subsonicCancelControl is the Cancel button.
	subsonicCancelControl
	// subsonicAddControl is the Add source button.
	subsonicAddControl
	// subsonicControls is how many controls take focus.
	subsonicControls
)

// Copy of the add flows, from the flow boards and in their voice.
const (
	// subsonicTitle is the title of the Add Navidrome / Subsonic dialog.
	subsonicTitle = "Add Navidrome / Subsonic"
	// serverURLCopy labels the server address.
	serverURLCopy = "Server URL"
	// usernameCopy labels the account name.
	usernameCopy = "Username"
	// passwordCopy labels the password.
	passwordCopy = "Password"
	// loggedInCopy starts the status line of a login that worked.
	loggedInCopy = "Connected"
	// connectingCopy is the status line while a login is in flight.
	connectingCopy = "Connecting…"
	// albumsCopy follows a server's album count.
	albumsCopy = " albums"
	// albumCopy follows a count of one album.
	albumCopy = " album"
	// subsonicAPICopy names a server that does not name its software, before its API version.
	subsonicAPICopy = "Subsonic API "
)

// newSubsonicDialog returns the dialog with empty fields and the focus on the Server URL.
//
// Parameters:
//   - adder: logs in to the server and adds it.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *subsonicDialog: the dialog.
func newSubsonicDialog(adder ServerAdder, run runFunc) *subsonicDialog {
	return &subsonicDialog{
		adder: adder, run: run, status: form.Status{Text: "", Tone: form.ToneNone}, url: form.NewInput(""),
		user: form.NewInput(""), password: form.NewMaskedInput(),
		focus: form.Focus{At: subsonicURLControl, Count: subsonicControls}, relink: "", title: subsonicTitle,
		action: addSourceCopy, gen: 0, adding: false,
	}
}

// newSubsonicSignIn returns the dialog that signs in to a Subsonic server again: its address
// and user filled in, and the focus on the password.
//
// Parameters:
//   - adder: logs in to the server.
//   - run: turns work into a command that runs outside the update loop.
//   - src: the server, by key and name.
//   - details: the server's address and user.
//
// Returns:
//   - *subsonicDialog: the dialog.
func newSubsonicSignIn(adder ServerAdder, run runFunc, src *Source, details serverDetails) *subsonicDialog {
	dialog := newSubsonicDialog(adder, run)

	dialog.relink, dialog.title, dialog.action = src.Key, signInDialogTitle(src.Name), signInButtonCopy
	dialog.url, dialog.user = form.NewInput(details.url), form.NewInput(details.user)
	dialog.focus.At = subsonicPasswordControl

	return dialog
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the button in focus or moves on from a field, the Password field's enter adds the
// source, and esc closes the dialog, as Cancel does. Every other key edits the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) Key(key, text string) (tea.Cmd, bool) {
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
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	}
}

// Land takes in the outcome of the dialog's test or add. An outcome the dialog no longer waits
// for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed, because its add succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *subsonicDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case subsonicTestedMsg:
		d.status = loginStatus(msg.err, &msg.login)

		return nil, false, true
	case serverAddedMsg:
		d.adding = false

		if msg.err == nil {
			return nil, true, true
		}

		d.status = failedStatus(msg.err)

		return nil, false, true
	default:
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
func (d *subsonicDialog) Paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release wipes the password, as the dialog closes.
func (d *subsonicDialog) Release() {
	d.password.Wipe()
}

// add starts adding the server, unless an add is in flight or a field is empty. The password
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the add, which delivers a serverAddedMsg, or nil.
func (d *subsonicDialog) add() tea.Cmd {
	filled, ok := d.form()
	if !ok || d.adding {
		return nil
	}

	d.password.Wipe()

	d.adding, d.gen = true, d.gen+1
	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	adder, gen, relink := d.adder, d.gen, d.relink

	return d.run(func(ctx context.Context) tea.Msg {
		if relink != "" {
			conn, err := adder.RelinkSubsonic(ctx, relink, filled.url, filled.user, filled.password)

			return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: true}
		}

		conn, login, err := adder.AddSubsonic(ctx, filled.url, filled.user, filled.password)

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: login.Albums, gen: gen, relinked: false}
	})
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *subsonicDialog) field() *form.Input {
	switch d.focus.At {
	case subsonicURLControl:
		return &d.url
	case subsonicUserControl:
		return &d.user
	case subsonicPasswordControl:
		return &d.password
	default:
		return nil
	}
}

// form returns what the fields hold, or puts in the status line the first field left empty.
//
// Returns:
//   - subsonicForm: the address, user and password.
//   - bool: whether every field holds something.
func (d *subsonicDialog) form() (subsonicForm, bool) {
	for _, each := range []struct {
		field *form.Input
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.Empty() {
			d.status = form.Status{Text: missingCopy + each.what, Tone: form.ToneFailed}

			return subsonicForm{}, false
		}
	}

	return subsonicForm{url: d.url.Text(), user: d.user.Text(), password: d.password.Secret()}, true
}

// press presses the control in focus: enter in a field moves to the next control, but the
// Password field's adds the source, as Add source does. Test tests the login, and Cancel
// closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case subsonicURLControl, subsonicUserControl:
		d.focus.Next()
	case subsonicPasswordControl, subsonicAddControl:
		return d.add(), false
	case subsonicTestControl:
		return d.test(), false
	case subsonicCancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// test starts testing the login, unless a field is empty or an add is in flight.
//
// Returns:
//   - tea.Cmd: the test, which delivers a subsonicTestedMsg, or nil.
func (d *subsonicDialog) test() tea.Cmd {
	filled, ok := d.form()
	if !ok || d.adding {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	adder, gen := d.adder, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		login, err := adder.TestSubsonic(ctx, filled.url, filled.user, filled.password)

		return subsonicTestedMsg{err: err, owner: d, login: login, gen: gen}
	})
}
