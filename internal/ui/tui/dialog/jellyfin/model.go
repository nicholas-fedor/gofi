// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Accounts signs in to the Jellyfin servers the dialogs ask for, adds them, signs in to them
// again and edits them, as the accounts manager does. Its calls run outside the update loop. The
// token goes only to the secrets store.
type Accounts interface {
	// Begin starts signing in to a new source of kind.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started, adds the source under a name no source has, and
	// registers its player.
	Add(ctx context.Context, kind string, flow signin.Flow) (accounts.Connection, signin.Result, error)
	// SignInAgain finishes a sign-in BeginAgain started and stores the new credentials for the
	// source with key.
	SignInAgain(ctx context.Context, key string, flow signin.Flow) (accounts.Connection, error)
	// Edit gives the source with key its new name and records the edit, signing in again when
	// the edit gives a password.
	Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (accounts.Connection, error)
	// EditSignIn finishes a sign-in BeginAgain started, then gives the source with key its new
	// name and the new credentials.
	EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (accounts.Connection, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in to the servers the dialogs add, sign in to again and edit.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Add Jellyfin dialog: the server's address and its Quick Connect code,
// which the user approves in Jellyfin, or a user and password in its password mode. It signs in
// to a server already added the same way. The wait for approval stops when the dialog closes or
// the address changes, and a password stays in its field only until the login takes it.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for Land.
type Dialog struct {
	// deps signs in to the server, adds it and saves its edit.
	deps Deps
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// flow is the Quick Connect sign-in whose code shows, or nil.
	flow signin.Flow
	// code is the code the user approves in Jellyfin, or "".
	code string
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

// Controls of the Add Jellyfin dialog, in focus order. The Quick Connect mode has the address,
// Use password and Cancel. The password mode has the address, the user and the password, then
// Quick Connect, Cancel and the add.
const (
	// urlControl is the Server URL field.
	urlControl = 0
	// usePasswordControl is the Use password button of the Quick Connect mode.
	usePasswordControl = 1
	// quickCancelControl is the Cancel button of the Quick Connect mode.
	quickCancelControl = 2
	// quickControls is how many controls the Quick Connect mode has.
	quickControls = 3
	// userControl is the Username field of the password mode.
	userControl = 1
	// passwordControl is the Password field of the password mode.
	passwordControl = 2
	// quickConnectControl is the Quick Connect button of the password mode.
	quickConnectControl = 3
	// cancelControl is the Cancel button of the password mode.
	cancelControl = 4
	// addControl is the add button of the password mode.
	addControl = 5
	// passwordControls is how many controls the password mode has.
	passwordControls = 6
	// nameControl is the Name field of an edit, before the address.
	nameControl = -1
	// quickSaveControl is the Save button of an edit's Quick Connect mode, after Cancel.
	quickSaveControl = 3
)

// Copy of the Add Jellyfin dialog, from its board and in its voice.
const (
	// title is the dialog's title.
	title = "Add Jellyfin"
	// quickConnectCodeCopy labels the code.
	quickConnectCodeCopy = "Quick Connect code"
	// waitingCopy is the status line while the code waits for approval.
	waitingCopy = "Waiting for approval in Jellyfin"
	// usePasswordCopy switches to the password mode.
	usePasswordCopy = "Use password"
	// quickConnectCopy switches back to the Quick Connect mode.
	quickConnectCopy = "Quick Connect"
)

// The dialogs are open dialogs that name their blank rows.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.GapLister = (*Dialog)(nil)
)

// New returns Add Jellyfin in its Quick Connect mode with empty fields and the focus on the
// address.
//
// Parameters:
//   - deps: the adder that signs in to the server and adds it, and how its calls run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, cancel: nil, flow: nil, code: "",
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), url: form.NewInput(""),
		user: form.NewInput(""), password: form.NewMaskedInput(), relink: "", editing: "", signedIn: "",
		title: title, action: signindialog.AddSourceCopy,
		focus: form.Focus{At: urlControl, Count: quickControls}, gen: 0, withPassword: false, busy: false,
	}
}

// NewSignIn returns the dialog that signs in to a Jellyfin server again, in its Quick Connect
// mode with its address and user filled in and the focus on the address.
//
// Parameters:
//   - deps: the adder that signs in to the server, and how its calls run.
//   - src: the server, by key and name, with its address and user.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, src *signindialog.Source) *Dialog {
	signIn := New(deps)

	signIn.relink, signIn.title, signIn.action = src.Key, signindialog.Title(src.Name), signindialog.SignInCopy
	signIn.url, signIn.user = form.NewInput(src.URL), form.NewInput(src.User)

	return signIn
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
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		if started, ok := msg.(startedMsg); ok && started.flow != nil {
			_ = started.flow.Close()
		}

		return nil, false, mine
	}

	switch msg := msg.(type) {
	case startedMsg:
		d.busy = false

		if msg.err != nil {
			d.status = status.Failed(msg.err)

			return nil, false, true
		}

		return d.wait(msg.flow, msg.code), false, true
	case signindialog.ServerAddedMsg:
		d.busy = false

		return nil, d.added(msg.Err), true
	case signindialog.SourceEditedMsg:
		d.busy = false

		return nil, d.added(msg.Err), true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Release stops the wait for approval and wipes the password, as the dialog closes.
func (d *Dialog) Release() {
	d.stopWait()
	d.password.Wipe()
}
