// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// linkPhase is where the SoundCloud dialog's sign-in stands.
type linkPhase int

// Accounts starts the SoundCloud sign-ins the dialogs ask for with the user's own app, adds the
// sources they approve, signs in to a source again and renames one, as the accounts manager does.
// Its calls run outside the update loop. The app's client ID and secret and the account's refresh
// token go only to the secrets store.
type Accounts interface {
	// Begin starts signing in to a new source of kind.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again, with the app it keeps.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started, adds the source under a name no source has, and
	// registers its player.
	Add(ctx context.Context, kind string, flow signin.Flow) (source.Connection, signin.Result, error)
	// SignInAgain finishes a sign-in BeginAgain started and stores the new sign-in for the source
	// with key.
	SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error)
	// Rename gives the source with key a new name, keeping its sign-in and its playback source.
	Rename(ctx context.Context, key, name string) (accounts.Account, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the dialogs' calls derive from.
	Parent context.Context //nolint:containedctx // The dialogs' calls derive from the TUI's lifetime.
	// Accounts starts the sign-ins, adds the sources Add SoundCloud asks for and renames them.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Add SoundCloud dialog: the user's own app, its client ID and its
// client secret, masked, then the step that waits for the user to allow gofi on SoundCloud,
// which the browser reaching gofi's redirect address or the address it ended on pasted by hand
// approves, whichever comes first. The same step, titled Sign in to and the source's name, signs
// in to a source again with the app it keeps. The fields keep what was typed until the dialog
// closes, so a sign-in that stops goes back to the form with them.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside
// the loop and hand their outcome back as messages for Land. The link stops listening as the
// dialog closes, however it closes.
type Dialog struct {
	// ctx bounds the dialog's calls and ends as the dialog closes.
	ctx context.Context //nolint:containedctx // The calls stop on their own when the dialog closes.
	// stop ends ctx.
	stop context.CancelFunc
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// deps starts the sign-in and adds the source.
	deps Deps
	// flow is the sign-in, or nil before it started.
	flow signin.Flow
	// prompt is the sign-in's first step: the page to open, the redirect address, whether gofi
	// listens for the browser, and the paste that may approve it.
	prompt signin.Prompt
	// source is the source a sign-in again is for, or nil for an add.
	source *signindialog.Source
	// title is the dialog's title.
	title string
	// status is the status line.
	status form.Status
	// id is the client ID.
	id form.Input
	// secret is the client secret, masked.
	secret form.Input
	// address is the address the browser ended on, as the user pastes it, masked, since it holds
	// the sign-in's one-time code.
	address form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the starts and the waits, so the outcome of one the dialog no longer waits
	// for is dropped.
	gen uint64
	// pastes numbers the pastes, so the outcome of one the dialog no longer waits for is
	// dropped.
	pastes uint64
	// phase is where the sign-in stands.
	phase linkPhase
	// starting reports whether the start of the sign-in is in flight.
	starting bool
	// waiting reports whether the wait for approval, and the add after it, is in flight.
	waiting bool
	// pasting reports whether a pasted address is being checked and traded.
	pasting bool
}

// Phases of the SoundCloud dialog.
const (
	// phaseForm asks for the app.
	phaseForm linkPhase = iota + 1
	// phaseAuthorize waits for the user to allow gofi.
	phaseAuthorize
)

// Controls of the Add SoundCloud dialog's form, in focus order.
const (
	// idControl is the Client ID field.
	idControl = iota
	// secretControl is the Client secret field.
	secretControl
	// cancelControl is the Cancel button.
	cancelControl
	// addControl is the Add source button.
	addControl
	// formControls is how many controls of the form take focus.
	formControls
)

// Controls of the SoundCloud dialog while the sign-in waits, in focus order.
const (
	// addressControl is the field the browser's address is pasted in.
	addressControl = iota
	// copyControl is the Copy link button.
	copyControl
	// waitCancelControl is the Cancel button.
	waitCancelControl
	// waitControls is how many controls take focus while the sign-in waits.
	waitControls
)

// The dialogs are open dialogs that name their blank rows.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.GapLister = (*Dialog)(nil)
	_ dialog.Dialog    = (*RenameDialog)(nil)
	_ dialog.GapLister = (*RenameDialog)(nil)
)

// New returns Add SoundCloud with empty fields and the focus on the client ID.
//
// Parameters:
//   - deps: the accounts that start the sign-in and add the source, the context the dialog's
//     calls derive from, and how they run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	ctx, stop := context.WithCancel(deps.Parent)

	return &Dialog{
		ctx: ctx, stop: stop, cancel: nil, deps: deps, flow: nil, prompt: signin.Prompt{}, source: nil, title: title,
		status: form.Status{Text: "", Tone: form.ToneNone}, id: form.NewInput(""), secret: form.NewMaskedInput(),
		address: form.NewMaskedInput(), focus: form.Focus{At: idControl, Count: formControls},
		gen: 0, pastes: 0, phase: phaseForm, starting: false, waiting: false, pasting: false,
	}
}

// NewSignIn returns the dialog that signs in to a SoundCloud source again: the step that waits
// for the user to allow gofi, titled Sign in to and the source's name, which starts the sign-in
// with the app the source keeps as it opens.
//
// Parameters:
//   - deps: the accounts that start the sign-in and keep it, the context the dialog's calls
//     derive from, and how they run.
//   - src: the source.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, src *signindialog.Source) *Dialog {
	signIn := New(deps)
	kept := *src

	signIn.source, signIn.title, signIn.phase = &kept, signindialog.Title(src.Name), phaseAuthorize
	signIn.focus = form.Focus{At: addressControl, Count: waitControls}

	return signIn
}

// Land takes in the outcome of the dialog's calls: the started sign-in, which then waits for the
// user, a pasted address, and the source added or signed in to. An outcome the dialog no longer
// waits for is dropped, and a sign-in that started for it stops listening.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait, or nil.
//   - bool: whether the dialog closed, because the source was added or signed in to.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	gen := d.gen
	if _, pasted := msg.(pastedMsg); pasted {
		gen = d.pastes
	}

	current, mine := dialog.Claim(d, gen, msg)
	if !current {
		if started, isStart := msg.(startedMsg); mine && isStart && started.flow != nil {
			_ = started.flow.Close()
		}

		return nil, false, mine
	}

	switch msg := msg.(type) {
	case startedMsg:
		return d.started(&msg), false, true
	case pastedMsg:
		return d.pasted(&msg), false, true
	case AddedMsg:
		return nil, d.added(&msg), true
	default:
		return nil, false, false
	}
}

// Release wipes the fields, stops the dialog's calls, and stops listening for the browser, as the
// dialog closes.
func (d *Dialog) Release() {
	d.id.Wipe()
	d.secret.Wipe()
	d.address.Wipe()
	d.stopWait()
	d.stop()

	if d.flow != nil {
		_ = d.flow.Close()

		d.flow = nil
	}
}
