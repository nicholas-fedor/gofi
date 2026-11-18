// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"context"
	"errors"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Keeper opens the secrets store the flows keep credentials in. Once the user picks the encrypted
// secrets file, it keeps them there. Its calls run outside the update loop, and credentials never
// fall back to plaintext.
type Keeper interface {
	// CheckSecrets opens the secrets store, or says why it cannot be opened.
	CheckSecrets(ctx context.Context) error
	// KeepSecretsFile creates or unlocks the encrypted secrets file, asking through asker, and
	// keeps credentials in it from now on.
	KeepSecretsFile(ctx context.Context, asker secrets.Asker) error
}

// Deps is what the secrets gate reaches.
type Deps struct {
	// Keeper opens the store, or is nil for a TUI with nothing to open it with, whose flows open
	// at once.
	Keeper Keeper
	// Refused reports whether the TUI refuses a flow before the store is asked, such as while a
	// hidden theme editor holds edits the flow's dialog would drop. It notes the refusal.
	Refused func() bool
}

// checkedMsg delivers whether the secrets store opened for a flow.
type checkedMsg struct {
	// err is why the store did not open, or nil.
	err error
	// then is the ask that waits for the store.
	then tea.Msg
	// choice is the choice the No keyring available dialog opens with, when it opens.
	choice int
}

// keptMsg delivers the outcome of keeping credentials in the secrets file for a flow.
type keptMsg struct {
	// err is the failure, or nil.
	err error
	// then is the ask that waits for the store.
	then tea.Msg
	// picked reports whether the user picked the file in the No keyring available dialog.
	picked bool
}

// askMsg asks for the No keyring available dialog in place of a flow.
type askMsg struct {
	// err is why the secrets file did not open, for a dialog that comes back to say so, or nil.
	err error
	// then is the ask that waits for the store.
	then tea.Msg
	// choice is the choice the dialog opens with.
	choice int
}

// The secrets holder opens the store the flows keep credentials in, and the passphrase prompt
// takes the terminal the TUI hands over.
var (
	_ Keeper          = (*secrets.Holder)(nil)
	_ tea.ExecCommand = (*passphrasePrompt)(nil)
)

// Spec returns the spec of the secrets gate, which delivers an [ask.SecretsMsg]'s ask once the
// store is open:
//   - a keyring that cannot be reached opens the No keyring available dialog in the flow's place.
//   - a secrets file that is locked, or not there yet, asks for its passphrase on the terminal.
//   - any other failure is logged, and the flow opens to say why it cannot keep credentials.
//   - the dialog's file asks for the passphrase, its retry checks the keyring again, and its skip
//     opens nothing.
//   - a file that opened tells the views credentials now go there. A file the user picked that
//     did not open brings the dialog back to say why.
//
// Parameters:
//   - deps: the store and the TUI's refusal.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(deps Deps) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg := msg.(type) {
			case ask.SecretsMsg:
				return nil, deps.gate(rt, &msg), true
			case askMsg:
				words := WordsFor(runtime.GOOS)
				if msg.err != nil {
					return NewFailed(msg.then, words, msg.err), nil, true
				}

				return New(msg.then, msg.choice, words), nil, true
			default:
				return nil, nil, false
			}
		},
		Land: deps.land,
	}
}

// check asks the store whether it opens.
//
// Parameters:
//   - rt: runs the check.
//   - then: the ask that waits for the store.
//   - choice: the choice the No keyring available dialog opens with, when it opens.
//
// Returns:
//   - tea.Cmd: the check, which delivers a checkedMsg, or the ask itself for a TUI with no store.
func (d Deps) check(rt *view.Runtime, then tea.Msg, choice int) tea.Cmd {
	keeper := d.Keeper
	if keeper == nil {
		return ask.Ask(then)
	}

	return rt.Run(func(ctx context.Context) tea.Msg {
		return checkedMsg{err: keeper.CheckSecrets(ctx), then: then, choice: choice}
	})
}

// checked answers a check of the store, as [Spec] describes.
//
// Parameters:
//   - rt: runs the prompt.
//   - msg: the check's outcome.
//
// Returns:
//   - tea.Cmd: the ask that waited, the dialog's ask, the prompt, or the log with the ask.
func (d Deps) checked(rt *view.Runtime, msg *checkedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		return ask.Ask(msg.then)
	case errors.Is(msg.err, secrets.ErrUnavailable):
		return ask.Ask(askMsg{err: nil, then: msg.then, choice: msg.choice})
	case errors.Is(msg.err, secrets.ErrLocked), errors.Is(msg.err, secrets.ErrNoFile):
		return d.prompt(rt, msg.then, false)
	default:
		logged := ask.LogMsg{Err: msg.err, Msg: "the secrets store did not open"}

		return tea.Batch(ask.Ask(logged), ask.Ask(msg.then))
	}
}

// gate checks the store for an ask, or takes the failure the ask carries as the check's.
//
// Parameters:
//   - rt: runs the check.
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the failure's answer, the ask itself for a TUI with no store, the check, or nil for
//     a refused flow.
func (d Deps) gate(rt *view.Runtime, msg *ask.SecretsMsg) tea.Cmd {
	if d.Refused != nil && d.Refused() {
		return nil
	}

	switch {
	case msg.Err != nil:
		cmd, _ := d.land(rt, checkedMsg{err: msg.Err, then: msg.Then, choice: FileControl})

		return cmd
	case d.Keeper == nil:
		return ask.Ask(msg.Then)
	default:
		return d.check(rt, msg.Then, FileControl)
	}
}

// land takes in the gate's outcomes, as [Spec] describes.
//
// Parameters:
//   - rt: runs the checks and the prompt.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of the gate's.
func (d Deps) land(rt *view.Runtime, msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case checkedMsg:
		return d.checked(rt, &msg), true
	case keptMsg:
		return kept(&msg), true
	case PickedMsg[tea.Msg]:
		switch msg.Choice {
		case FileControl:
			return d.prompt(rt, msg.Flow, true), true
		case RetryControl:
			return d.check(rt, msg.Flow, RetryControl), true
		default:
			return nil, true
		}
	default:
		return nil, false
	}
}

// prompt hands the terminal to the passphrase prompt of the secrets file, then takes it back. The
// prompt keeps credentials in the file once it opens.
//
// Parameters:
//   - rt: bounds the prompt.
//   - then: the ask that waits for the store.
//   - picked: whether the user picked the file in the No keyring available dialog.
//
// Returns:
//   - tea.Cmd: the prompt, which delivers a keptMsg, or the ask itself for a TUI with no store.
func (d Deps) prompt(rt *view.Runtime, then tea.Msg, picked bool) tea.Cmd {
	if d.Keeper == nil {
		return ask.Ask(then)
	}

	asking := newPassphrasePrompt(rt.Ctx, d.Keeper.KeepSecretsFile)

	return tea.Exec(asking, func(err error) tea.Msg {
		return keptMsg{err: err, then: then, picked: picked}
	})
}

// kept answers the outcome of keeping credentials in the secrets file, as [Spec] describes.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the asks the outcome makes of the TUI.
func kept(msg *keptMsg) tea.Cmd {
	if msg.err == nil {
		return tea.Batch(ask.Ask(msg.then), ask.Ask(ask.StoreChangedMsg{}))
	}

	logged := ask.Ask(ask.LogMsg{Err: msg.err, Msg: "could not keep credentials in the secrets file"})

	if msg.picked {
		return tea.Batch(logged, ask.Ask(askMsg{err: msg.err, then: msg.then, choice: FileControl}))
	}

	return tea.Batch(logged, ask.Ask(msg.then))
}
