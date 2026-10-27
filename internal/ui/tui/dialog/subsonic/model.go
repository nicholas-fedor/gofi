// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Adder signs in to the Subsonic servers the dialog asks for, adds them and signs in to them
// again, as the accounts manager does. Its calls run outside the update loop. Credentials go only
// to the secrets store, and a password outlives no call.
type Adder interface {
	// Test signs in to a source of kind as adding it would, storing nothing.
	Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error)
	// Add signs in to a source of kind, adds it under a name no source has, and registers its
	// player.
	Add(ctx context.Context, kind, method string, in *signin.Inputs) (accounts.Connection, signin.Result, error)
	// SignInAgain signs in to the source with key again and stores the new credentials for it.
	SignInAgain(ctx context.Context, key, method string, in *signin.Inputs) (accounts.Connection, error)
}

// Editor tests and saves the edits of the Subsonic servers the Edit dialog asks for. Its calls
// run outside the update loop.
type Editor interface {
	// EditSubsonic gives the Subsonic server with key its new name, address, user and password.
	EditSubsonic(ctx context.Context, key, name string, edit *subsonic.Edit) (accounts.Connection, error)
	// TestSubsonicEdit logs in to the Subsonic server with key as the edit would, storing nothing.
	TestSubsonicEdit(ctx context.Context, key string, edit *subsonic.Edit) (signin.Result, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Adder logs in to the servers Add Navidrome / Subsonic adds and signs in to again.
	Adder Adder
	// Editor tests and saves the edits of the Edit dialog.
	Editor Editor
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Add Navidrome / Subsonic dialog: the server's address, user and password, the
// outcome of the last test or add, and the control in focus. The password stays in its field
// only until the add takes it.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcome back as messages for Land.
type Dialog struct {
	// deps logs in to the server and adds it.
	deps Deps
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

// Controls of the Add Navidrome / Subsonic dialog, in focus order, which [Dialog.Click] and the
// dialog's [dialog.ControlZone] tags count in.
const (
	// URLControl is the Server URL field.
	URLControl = iota
	// UserControl is the Username field.
	UserControl
	// PasswordControl is the Password field.
	PasswordControl
	// TestControl is the Test button.
	TestControl
	// CancelControl is the Cancel button.
	CancelControl
	// AddControl is the Add source button.
	AddControl
	// Controls is how many controls take focus.
	Controls
)

// Copy of Add Navidrome / Subsonic, from its flow board and in its voice.
const (
	// title is the title of the Add Navidrome / Subsonic dialog.
	title = "Add Navidrome / Subsonic"
	// loggedInCopy starts the status line of a login that worked.
	loggedInCopy = "Connected"
	// albumsCopy follows a server's album count.
	albumsCopy = " albums"
	// albumCopy follows a count of one album.
	albumCopy = " album"
)

// The dialogs are open dialogs that name their blank rows.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.GapLister = (*Dialog)(nil)
	_ dialog.Dialog    = (*EditDialog)(nil)
	_ dialog.GapLister = (*EditDialog)(nil)
)

// New returns Add Navidrome / Subsonic with empty fields and the focus on the Server URL.
//
// Parameters:
//   - deps: the adder that logs in to the server and adds it, and how its calls run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, status: form.Status{Text: "", Tone: form.ToneNone}, url: form.NewInput(""),
		user: form.NewInput(""), password: form.NewMaskedInput(),
		focus: form.Focus{At: URLControl, Count: Controls}, relink: "", title: title,
		action: signindialog.AddSourceCopy, gen: 0, adding: false,
	}
}

// NewSignIn returns the dialog that signs in to a Subsonic server again: its address and user
// filled in, and the focus on the password.
//
// Parameters:
//   - deps: the adder that logs in to the server, and how its calls run.
//   - src: the server, by key and name, with its address and user.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, src *signindialog.Source) *Dialog {
	signIn := New(deps)

	signIn.relink, signIn.title, signIn.action = src.Key, signindialog.Title(src.Name), signindialog.SignInCopy
	signIn.url, signIn.user = form.NewInput(src.URL), form.NewInput(src.User)
	signIn.focus.At = PasswordControl

	return signIn
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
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
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case testedMsg:
		d.status = loginStatus(msg.err, &msg.found)

		return nil, false, true
	case signindialog.ServerAddedMsg:
		d.adding = false

		if msg.Err == nil {
			return nil, true, true
		}

		d.status = status.Failed(msg.Err)

		return nil, false, true
	default:
		return nil, false, false
	}
}

// Release wipes the password, as the dialog closes.
func (d *Dialog) Release() {
	d.password.Wipe()
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}
