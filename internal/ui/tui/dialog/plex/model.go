// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// linkPhase is where the Link Plex dialog's sign-in stands.
type linkPhase int

// Linker links the Plex servers the dialog asks for through plex.tv, and links them again. Its
// calls run outside the update loop. The tokens go only to the secrets store.
type Linker interface {
	// StartPlex starts a plex.tv sign-in with a code to enter at plex.tv/link.
	StartPlex(ctx context.Context) (*plex.Link, error)
	// WaitPlex waits for the user to approve the code, then lists the servers to offer.
	WaitPlex(ctx context.Context, link *plex.Link) ([]plex.Resource, error)
	// AddPlex adds a server of the approved account.
	AddPlex(ctx context.Context, link *plex.Link, server *plex.Resource) (accounts.Connection, error)
	// RelinkPlex stores the approved account's new tokens for the server with key.
	RelinkPlex(ctx context.Context, key string, link *plex.Link) (accounts.Connection, error)
}

// Editor renames the Plex servers the Edit dialog asks for. Its calls run outside the update
// loop.
type Editor interface {
	// RenameSource gives the server with key a new name.
	RenameSource(ctx context.Context, key, name string) (accounts.Connection, error)
}

// Deps is what the dialogs call outside themselves.
type Deps struct {
	// Parent is the context the waits for approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Linker signs in through plex.tv and adds the servers Link Plex links.
	Linker Linker
	// Editor saves the new names of the Edit dialog.
	Editor Editor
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
	// link is the sign-in, or nil before plex.tv gave a code.
	link *plex.Link
	// relink is the key of the source the dialog links again, or "" for a new server.
	relink string
	// status is the status line, when the phase does not make its own.
	status form.Status
	// choices are the servers to choose from.
	choices []plex.Resource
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
//   - deps: the linker that signs in through plex.tv and adds the server, how its calls run, and
//     the clock the countdown counts with.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, expires: time.Time{}, cancel: nil, link: nil,
		status: form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, choices: nil, relink: "",
		focus: form.Focus{At: copyControl, Count: codeControls}, choice: 0, gen: 0, phase: phaseStarting,
	}
}

// NewSignIn returns Link Plex for a Plex source already added, which links it again with the
// account the user approves.
//
// Parameters:
//   - deps: the linker that signs in through plex.tv, how its calls run, and the clock the
//     countdown counts with.
//   - src: the source, by key.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, src *signin.Source) *Dialog {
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
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case startedMsg:
		return d.started(&msg), false, true
	case approvedMsg:
		return d.approved(&msg), false, true
	case tickMsg:
		return d.tick(), false, true
	case signin.ServerAddedMsg:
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

	if d.link != nil {
		d.link.Forget()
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
