// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Adder signs in to the Jellyfin servers the dialog asks for, adds them, and signs in to them
// again. Its calls run outside the update loop. The token goes only to the secrets store.
type Adder interface {
	// StartJellyfin starts a Quick Connect sign-in to the server at rawURL.
	StartJellyfin(ctx context.Context, rawURL string) (*jellyfin.QuickConnect, error)
	// AddJellyfin waits for the user to approve the Quick Connect code, then adds the server.
	AddJellyfin(ctx context.Context, qc *jellyfin.QuickConnect) (accounts.Connection, error)
	// RelinkJellyfin waits for the user to approve the Quick Connect code, then stores the new
	// token for the server with key.
	RelinkJellyfin(ctx context.Context, key string, qc *jellyfin.QuickConnect) (accounts.Connection, error)
	// AddJellyfinPassword logs in with a password and adds the server.
	AddJellyfinPassword(ctx context.Context, rawURL, user string, password secrets.Secret) (accounts.Connection, error)
	// RelinkJellyfinPassword logs in with a password and stores the new token for the server
	// with key.
	RelinkJellyfinPassword(
		ctx context.Context, key, rawURL, user string, password secrets.Secret,
	) (accounts.Connection, error)
}

// Editor saves the edits of the Jellyfin servers the Edit dialog asks for, signing in again with
// Quick Connect or a password when the edit does. Its calls run outside the update loop.
type Editor interface {
	// EditJellyfin gives the Jellyfin server with key its new name and address, keeping its token.
	EditJellyfin(ctx context.Context, key, name, rawURL string) (accounts.Connection, error)
	// StartJellyfinEdit starts a Quick Connect sign-in to the server at rawURL, as the device the
	// tokens of the server with key are tied to.
	StartJellyfinEdit(ctx context.Context, key, rawURL string) (*jellyfin.QuickConnect, error)
	// EditJellyfinQuick waits for the user to approve the Quick Connect code, then saves the edit
	// with the new token.
	EditJellyfinQuick(ctx context.Context, key, name string, qc *jellyfin.QuickConnect) (accounts.Connection, error)
	// EditJellyfinPassword logs in with a password, then saves the edit with the new token.
	EditJellyfinPassword(
		ctx context.Context, key, name, rawURL, user string, password secrets.Secret,
	) (accounts.Connection, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Adder signs in to the servers Add Jellyfin adds and signs in to again.
	Adder Adder
	// Editor saves the edits of the Edit dialog.
	Editor Editor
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
		deps: deps, cancel: nil, qc: nil,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), url: form.NewInput(""),
		user: form.NewInput(""), password: form.NewMaskedInput(), relink: "", editing: "", signedIn: "",
		title: title, action: signin.AddSourceCopy,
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
func NewSignIn(deps Deps, src *signin.Source) *Dialog {
	signIn := New(deps)

	signIn.relink, signIn.title, signIn.action = src.Key, signin.Title(src.Name), signin.SignInCopy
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
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case startedMsg:
		d.busy = false

		if msg.err != nil {
			d.status = status.Failed(msg.err)

			return nil, false, true
		}

		return d.wait(msg.qc), false, true
	case signin.ServerAddedMsg:
		d.busy = false

		return nil, d.added(msg.Err), true
	case signin.SourceEditedMsg:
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
