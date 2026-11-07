// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Linker signs in to Last.fm with the user's own API account, as the Link Last.fm dialog asks.
// Its calls run outside the update loop, and the API account and the sign-in go only to the
// secrets store.
type Linker interface {
	// Begin starts a sign-in to service with method and what the user gave.
	Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error)
	// Link waits for the rest of a sign-in to service, stores it and returns the account's name.
	Link(ctx context.Context, service string, flow signin.Flow) (string, error)
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the wait derives from.
	Parent context.Context //nolint:containedctx // The dialog's wait derives from the TUI's lifetime.
	// Linker starts the sign-in and waits for it.
	Linker Linker
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// phase is where the Link Last.fm dialog's sign-in stands.
type phase int

// Dialog is the Link Last.fm dialog. It asks for the user's own API key and shared secret,
// masked. Then it shows the page where the user allows gofi while the sign-in waits for it. Last,
// it shows the account it linked. The API account leaves its fields as the sign-in starts. It
// stays inside the sign-in's flow until the sign-in is stored or the dialog closes. The wait stops when the
// dialog closes.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type Dialog struct {
	// deps starts the sign-in and waits for it.
	deps Deps
	// cancel stops the wait, or is nil while none runs.
	cancel context.CancelFunc
	// flow is the sign-in, or nil before Last.fm gave a token.
	flow signin.Flow
	// page is where the user allows gofi, or "" before Last.fm gave a token. It carries the API
	// key, so it goes only to the screen and the clipboard.
	page string
	// user is the account linked, once the sign-in is stored.
	user string
	// status is the status line.
	status form.Status
	// apiKey is the API key, masked.
	apiKey form.Input
	// secret is the shared secret, masked.
	secret form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// phase is where the sign-in stands.
	phase phase
	// starting reports whether the start of the sign-in is in flight.
	starting bool
}

// Phases of the Link Last.fm dialog.
const (
	// formPhase asks for the API account.
	formPhase phase = iota + 1
	// waitingPhase waits for the user to allow gofi.
	waitingPhase
	// donePhase names the account linked.
	donePhase
)

// Controls of the Link Last.fm dialog's form, in focus order. While the sign-in waits, Copy
// link and Cancel take focus. Once it is done, Done alone takes focus.
const (
	// keyControl is the API key field.
	keyControl = iota
	// secretControl is the Shared secret field.
	secretControl
	// cancelControl is the Cancel button.
	cancelControl
	// continueControl is the Continue button.
	continueControl
	// formControls is how many controls of the form take focus.
	formControls
)

// Controls of the Link Last.fm dialog while the sign-in waits, in focus order.
const (
	// copyControl is the Copy link button.
	copyControl = iota
	// waitCancelControl is the Cancel button.
	waitCancelControl
	// waitControls is how many controls take focus while the sign-in waits.
	waitControls
)

// Copy of the Link Last.fm dialog, from its boards.
const (
	// title is the dialog's title.
	title = "Link Last.fm"
	// accountLeadCopy comes before the page that creates an API account.
	accountLeadCopy = "Create an API account at "
	// accountPageCopy is the page that creates an API account.
	accountPageCopy = "last.fm/api/account/create"
	// apiKeyCopy labels the API key.
	apiKeyCopy = "API key"
	// sharedSecretCopy labels the shared secret.
	sharedSecretCopy = "Shared secret"
	// sharedSecretWhatCopy names the shared secret in the status line of a field left empty.
	sharedSecretWhatCopy = "shared secret"
	// authPageCopy is the page where the user allows gofi, as the line shows it.
	authPageCopy = "last.fm/api/auth"
	// allowCopy follows the page where the user allows gofi.
	allowCopy = " and allow gofi to scrobble."
	// linkedAsTitleCopy comes before the account linked.
	linkedAsTitleCopy = "Linked as "
	// doneCopy is the button that closes the dialog once the sign-in is done.
	doneCopy = "Done"
	// wrongAPIAccountCopy is the status line of a refused API account.
	wrongAPIAccountCopy = "Wrong API key or shared secret"
	// notAllowedCopy is the status line of a sign-in the user did not allow in time.
	notAllowedCopy = "Last.fm did not allow gofi in time"
)

// The Link Last.fm dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
)

// New returns the dialog with empty fields and the focus on the API key.
//
// Parameters:
//   - deps: the linker that starts the sign-in and waits for it, the context the wait derives
//     from, and how its calls run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, cancel: nil, flow: nil, page: "", user: "",
		status: form.Status{Text: "", Tone: form.ToneNone}, apiKey: form.NewMaskedInput(),
		secret: form.NewMaskedInput(),
		focus:  form.Focus{At: keyControl, Count: formControls}, gen: 0, phase: formPhase,
		starting: false,
	}
}

// Land takes in the outcome of the dialog's calls: the token and the account linked. The token
// then waits for the user. An outcome the dialog no longer waits for is dropped, and so is a
// wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait, or the command that tells the Settings view of the link, or nil.
//   - bool: whether the dialog closed, which it never does on its own.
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
		return d.started(&msg), false, true
	case linkedMsg:
		return d.linked(&msg), false, true
	default:
		return nil, false, false
	}
}

// Release wipes the fields as the dialog closes. It also stops the wait and drops the sign-in.
func (d *Dialog) Release() {
	d.apiKey.Wipe()
	d.secret.Wipe()
	d.stopWait()

	d.drop()
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}
