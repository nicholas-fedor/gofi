// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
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
	// status is the status line.
	status flowStatus
	// url is the server address.
	url textField
	// user is the account name.
	user textField
	// password is the account's password, masked.
	password textField
	// focus is the control in focus.
	focus focusRing
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// adding reports whether an add is in flight.
	adding bool
}

// subsonicForm is what the dialog's fields hold, taken for one call.
type subsonicForm struct {
	// url is the server address.
	url string
	// user is the account name.
	user string
	// password is the account's password.
	password secrets.Secret
}

// subsonicTestedMsg delivers the outcome of testing a Subsonic login.
type subsonicTestedMsg struct {
	// err is the failure, or nil.
	err error
	// login is what the server reported.
	login remote.SubsonicLogin
	// gen is the call's number.
	gen uint64
}

// serverAddedMsg delivers the outcome of adding a server. A server that was added joins the
// sources whether its dialog still shows or not.
type serverAddedMsg struct {
	// err is the failure, or nil when the server was added.
	err error
	// conn is the added server's connection.
	conn remote.Connection
	// albums is how many albums the server holds, or [subsonic.TotalUnknown].
	albums int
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
		adder: adder, run: run, status: flowStatus{text: "", tone: toneNone}, url: newTextField(""),
		user: newTextField(""), password: newMaskedField(),
		focus: focusRing{at: subsonicURLControl, count: subsonicControls}, gen: 0, adding: false,
	}
}

// add starts adding the server, unless an add is in flight or a field is empty. The password
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the add, which delivers a serverAddedMsg, or nil.
func (d *subsonicDialog) add() tea.Cmd {
	form, ok := d.form()
	if !ok || d.adding {
		return nil
	}

	d.password.wipe()

	d.adding, d.gen = true, d.gen+1
	d.status = flowStatus{text: connectingCopy, tone: toneBusy}

	adder, gen := d.adder, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		conn, login, err := adder.AddSubsonic(ctx, form.url, form.user, form.password)

		return serverAddedMsg{err: err, conn: conn, albums: login.Albums, gen: gen}
	})
}

// field returns the field in focus.
//
// Returns:
//   - *textField: the field, or nil while a button has focus.
func (d *subsonicDialog) field() *textField {
	switch d.focus.at {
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
		field *textField
		what  string
	}{{&d.url, "server URL"}, {&d.user, "username"}, {&d.password, "password"}} {
		if each.field.empty() {
			d.status = flowStatus{text: missingCopy + each.what, tone: toneFailed}

			return subsonicForm{}, false
		}
	}

	return subsonicForm{url: d.url.text(), user: d.user.text(), password: d.password.secret()}, true
}

// key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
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
func (d *subsonicDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == escKey:
		return nil, true
	case key == enterKey:
		return d.press()
	case d.focus.move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.cursorKey(key) && field.edit(key, text) {
			d.status = flowStatus{text: "", tone: toneNone}
		}

		return nil, false
	}
}

// land takes in the outcome of the dialog's test or add. An outcome the dialog no longer waits
// for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the dialog closed, because its add succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *subsonicDialog) land(msg tea.Msg) (closed, ok bool) {
	switch msg := msg.(type) {
	case subsonicTestedMsg:
		if msg.gen == d.gen {
			d.status = loginStatus(msg.err, &msg.login)
		}

		return false, true
	case serverAddedMsg:
		if msg.gen != d.gen {
			return false, true
		}

		d.adding = false

		if msg.err == nil {
			return true, true
		}

		d.status = failedStatus(msg.err)

		return false, true
	default:
		return false, false
	}
}

// paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
func (d *subsonicDialog) paste(text string) {
	field := d.field()
	if field != nil {
		field.insert(text)

		d.status = flowStatus{text: "", tone: toneNone}
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the
// Password field's adds the source, as Add source does. Test tests the login, and Cancel
// closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) press() (tea.Cmd, bool) {
	switch d.focus.at {
	case subsonicURLControl, subsonicUserControl:
		d.focus.next()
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

// release wipes the password, as the dialog closes.
func (d *subsonicDialog) release() {
	d.password.wipe()
}

// test starts testing the login, unless a field is empty or an add is in flight.
//
// Returns:
//   - tea.Cmd: the test, which delivers a subsonicTestedMsg, or nil.
func (d *subsonicDialog) test() tea.Cmd {
	form, ok := d.form()
	if !ok || d.adding {
		return nil
	}

	d.gen++

	d.status = flowStatus{text: connectingCopy, tone: toneBusy}

	adder, gen := d.adder, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		login, err := adder.TestSubsonic(ctx, form.url, form.user, form.password)

		return subsonicTestedMsg{err: err, login: login, gen: gen}
	})
}

// loginStatus returns the status line of a test: the server's software and version and its
// album count after Connected, such as "Connected · Navidrome 0.58 · 2,104 albums", or why the
// login failed.
//
// Parameters:
//   - err: the test's failure, or nil.
//   - login: what the server reported.
//
// Returns:
//   - flowStatus: the status line.
func loginStatus(err error, login *remote.SubsonicLogin) flowStatus {
	if err != nil {
		return failedStatus(err)
	}

	text := loggedInCopy + separator + subsonicLabel(&login.Server)

	switch {
	case login.Albums == 1:
		text += separator + thousands(login.Albums) + albumCopy
	case login.Albums >= 0:
		text += separator + thousands(login.Albums) + albumsCopy
	default:
		// The server does not count its albums.
	}

	return flowStatus{text: text, tone: toneDone}
}

// subsonicLabel names a Subsonic server's software and version for the status line, such as
// Navidrome 0.58.
//
// Parameters:
//   - server: what the server reported.
//
// Returns:
//   - string: the label, or "Subsonic API" and its version when the server does not name its
//     software.
func subsonicLabel(server *subsonic.Server) string {
	if server.Type == "" {
		return subsonicAPICopy + server.API
	}

	label := capitalized(server.Type)
	if server.Version != "" {
		label += " " + server.Version
	}

	return label
}
