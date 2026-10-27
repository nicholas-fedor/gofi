// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// linkPhase is where the Link Plex dialog's sign-in stands.
type linkPhase int

// Accounts signs in to the Plex servers the dialogs ask for through plex.tv, adds them, signs in
// to them again and renames them, as the accounts manager does. Its calls run outside the update
// loop. The tokens go only to the secrets store.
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
	// RenameSource gives the server with key a new name.
	RenameSource(ctx context.Context, key, name string) (accounts.Connection, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in through plex.tv, adds the servers Link Plex links and renames them.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock the countdown counts with.
	Now func() time.Time
}

// Dialog is the Link Plex dialog: the code the user enters at plex.tv/link and how long it
// stays valid, while the sign-in waits for approval, then the account's servers to choose from
// when it owns several. It links a Plex source already added the same way. The wait stops when
// the dialog closes, and the account token stays inside the link until a server is added.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for Land.
type Dialog struct {
	// expires is when the code stops being valid, by now, or zero when plex.tv did not say.
	expires time.Time
	// deps signs in through plex.tv and adds the server.
	deps Deps
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// flow is the sign-in, or nil before plex.tv gave a code.
	flow signin.Flow
	// pick records the server chosen among choices, or is nil before the servers are offered.
	pick func(index int) error
	// code is the code the user enters at plex.tv/link, or "" before plex.tv gave one.
	code string
	// relink is the key of the source the dialog links again, or "" for a new server.
	relink string
	// status is the status line, when the phase does not make its own.
	status form.Status
	// choices are the names of the servers to choose from.
	choices []string
	// focus is the control in focus.
	focus form.Focus
	// choice is the server chosen among choices.
	choice int
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// phase is where the sign-in stands.
	phase linkPhase
}

// Phases of the Link Plex dialog.
const (
	// phaseStarting waits for plex.tv to give a code.
	phaseStarting linkPhase = iota + 1
	// phaseWaiting shows the code while the user approves it.
	phaseWaiting
	// phaseChoosing lists the account's servers to choose from.
	phaseChoosing
	// phaseAdding adds the chosen server.
	phaseAdding
	// phaseFailed shows why the sign-in stopped.
	phaseFailed
)

// Controls of the Link Plex dialog while it shows the code, in focus order. While it lists the
// servers, each server takes focus first, then Cancel and Add source.
const (
	// copyControl is the Copy link button.
	copyControl = 0
	// cancelControl is the Cancel button.
	cancelControl = 1
	// codeControls is how many controls take focus while the code shows.
	codeControls = 2
	// choiceButtons is how many buttons follow the servers: Cancel and Add source.
	choiceButtons = 2
)

// Copy of the Link Plex dialog, from its board and in its voice.
const (
	// title is the dialog's title.
	title = "Link Plex"
	// linkCopy is the link page as the line shows it.
	linkCopy = "plex.tv/link"
	// chooseServerCopy heads the account's servers.
	chooseServerCopy = "Choose a server:"
	// noServerCopy is the status line of an account with no server.
	noServerCopy = "The Plex account has no server"
	// tickEvery is how often the countdown moves on.
	tickEvery = time.Second
)

// The dialogs are open dialogs that name their blank rows.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.GapLister = (*Dialog)(nil)
	_ dialog.Dialog    = (*EditDialog)(nil)
	_ dialog.GapLister = (*EditDialog)(nil)
)

// New returns Link Plex for a new server, which asks plex.tv for a code as it opens.
//
// Parameters:
//   - deps: the accounts that sign in through plex.tv and add the server, how its calls run, and
//     the clock the countdown counts with.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, expires: time.Time{}, cancel: nil, flow: nil, pick: nil, code: "",
		status: form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, choices: nil, relink: "",
		focus: form.Focus{At: copyControl, Count: codeControls}, choice: 0, gen: 0, phase: phaseStarting,
	}
}

// NewSignIn returns Link Plex for a Plex source already added, which links it again with the
// account the user approves.
//
// Parameters:
//   - deps: the accounts that sign in through plex.tv, how its calls run, and the clock the
//     countdown counts with.
//   - src: the source, by key.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, src *signindialog.Source) *Dialog {
	signIn := New(deps)

	signIn.relink = src.Key

	return signIn
}

// Land takes in the outcome of the dialog's calls: the code, which then waits for approval,
// the servers to choose from, the countdown's ticks, and the server added or linked. An outcome
// the dialog no longer waits for is dropped, and so is a wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the dialog closed, because the server was added or linked.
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
		return d.started(&msg), false, true
	case approvedMsg:
		return d.approved(&msg), false, true
	case tickMsg:
		return d.tick(), false, true
	case signindialog.ServerAddedMsg:
		if msg.Err == nil {
			return nil, true, true
		}

		d.fail(msg.Err)

		return nil, false, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *Dialog) Paste(string) tea.Cmd { return nil }

// Release stops the wait for approval and drops the account token, as the dialog closes.
func (d *Dialog) Release() {
	d.stopWait()

	if d.flow != nil {
		_ = d.flow.Close()
	}
}

// fail shows why the sign-in stopped, unless the dialog stopped it itself.
//
// Parameters:
//   - err: the failure.
func (d *Dialog) fail(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	d.stopWait()

	d.phase, d.status = phaseFailed, status.Failed(err)
}
