// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"context"
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/prompt"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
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

// Deps is what the secrets gate runs with.
type Deps struct {
	// Keeper opens the store, and its flows open at once. It is nil for a TUI with nothing to open
	// the store with.
	Keeper Keeper
	// Refused reports whether the TUI refuses a flow before the store is asked, such as while a
	// hidden theme editor holds edits the flow's dialog would drop, and notes the refusal.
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

// pickedMsg asks the TUI to carry out the No keyring available dialog's choice for its flow.
type pickedMsg[F any] struct {
	// Flow is the flow that waits for the store.
	Flow F
	// Choice is the control of the choice picked, which is the encrypted file, the retry, or the
	// skip.
	Choice int
}

// The secrets holder opens the store the flows keep credentials in.
var _ Keeper = (*secrets.Holder)(nil)

// check asks the store whether it opens.
//
// Parameters:
//   - rt: runs the check.
//   - then: the ask that waits for the store.
//   - choice: the choice the No keyring available dialog opens with, when it opens.
//
// Returns:
//   - tea.Cmd: the check, which delivers a checkedMsg, or the ask itself for a TUI with no store.
func (d Deps) check(rt *dialog.Runtime, then tea.Msg, choice int) tea.Cmd {
	keeper := d.Keeper
	if keeper == nil {
		return ask.Ask(then)
	}

	return rt.Run(func(ctx context.Context) tea.Msg {
		return checkedMsg{err: keeper.CheckSecrets(ctx), then: then, choice: choice}
	})
}

// checked answers a check of the store.
//
// Parameters:
//   - rt: runs the prompt.
//   - msg: the check's outcome.
//
// Returns:
//   - tea.Cmd: the ask that waited, the dialog's ask, the prompt, or the log with the ask.
func (d Deps) checked(rt *dialog.Runtime, msg *checkedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		return ask.Ask(msg.then)
	case errors.Is(msg.err, secrets.ErrUnavailable):
		return ask.Ask(askMsg{err: nil, then: msg.then, choice: msg.choice})
	case errors.Is(msg.err, secrets.ErrLocked), errors.Is(msg.err, secrets.ErrNoFile):
		return d.prompt(rt, keptMsg{err: nil, then: msg.then, picked: false})
	default:
		logged := ask.LogMsg{Err: msg.err, Msg: "the secrets store did not open"}

		return tea.Batch(ask.Ask(logged), ask.Ask(msg.then))
	}
}

// gate checks the store for an ask, or takes the failure the ask came with as the check's.
//
// Parameters:
//   - rt: runs the check.
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the failure's answer, the ask itself for a TUI with no store, the check, or nil for
//     a refused flow.
func (d Deps) gate(rt *dialog.Runtime, msg *ask.SecretsMsg) tea.Cmd {
	if d.Refused != nil && d.Refused() {
		return nil
	}

	switch {
	case msg.Err != nil:
		cmd, _ := d.land(rt, checkedMsg{err: msg.Err, then: msg.Then, choice: fileControl})

		return cmd
	case d.Keeper == nil:
		return ask.Ask(msg.Then)
	default:
		return d.check(rt, msg.Then, fileControl)
	}
}

// land takes in the gate's outcomes.
//
// Parameters:
//   - rt: runs the checks and the prompt.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of the gate's.
func (d Deps) land(rt *dialog.Runtime, msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case checkedMsg:
		return d.checked(rt, &msg), true
	case keptMsg:
		return kept(&msg), true
	case pickedMsg[tea.Msg]:
		switch msg.Choice {
		case fileControl:
			return d.prompt(rt, keptMsg{err: nil, then: msg.Flow, picked: true}), true
		case retryControl:
			return d.check(rt, msg.Flow, retryControl), true
		default:
			return nil, true
		}
	default:
		return nil, false
	}
}

// prompt hands the terminal to the passphrase prompt of the secrets file and then takes it back.
// The prompt keeps credentials in the file once it opens.
//
// Parameters:
//   - rt: bounds the prompt.
//   - outcome: the outcome the prompt delivers, with the ask that waits for the store and whether
//     the user picked the file, into which the prompt fills its failure.
//
// Returns:
//   - tea.Cmd: the prompt, which delivers the outcome, or the ask itself for a TUI with no store.
func (d Deps) prompt(rt *dialog.Runtime, outcome keptMsg) tea.Cmd {
	if d.Keeper == nil {
		return ask.Ask(outcome.then)
	}

	return terminal.HandOver(rt.Ctx, func(ctx context.Context, in prompt.Input, out io.Writer) error {
		return askPassphrase(ctx, d.Keeper.KeepSecretsFile, in, out)
	}, func(err error) tea.Msg {
		outcome.err = err

		return outcome
	})
}

// kept answers the outcome of keeping credentials in the secrets file.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the asks the outcome makes of the TUI, or nil once the user left at the prompt.
func kept(msg *keptMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		return tea.Batch(ask.Ask(msg.then), ask.Ask(ask.StoreChangedMsg{}))
	case errors.Is(msg.err, context.Canceled):
		// The user left at the prompt. A TUI of gofi serve that opens again as it was left starts
		// without the ask.
		return nil
	default:
	}

	logged := ask.Ask(ask.LogMsg{Err: msg.err, Msg: "could not keep credentials in the secrets file"})

	if msg.picked {
		return tea.Batch(logged, ask.Ask(askMsg{err: msg.err, then: msg.then, choice: fileControl}))
	}

	return tea.Batch(logged, ask.Ask(msg.then))
}
