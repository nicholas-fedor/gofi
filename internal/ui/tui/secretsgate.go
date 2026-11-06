// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
)

// SecretsKeeper opens the secrets store the add and sign-in flows keep credentials in. Once the
// user picks the encrypted secrets file, it keeps them there. Its calls run outside the update
// loop, and credentials never fall back to plaintext.
type SecretsKeeper interface {
	// CheckSecrets opens the secrets store, or says why it cannot be opened.
	CheckSecrets(ctx context.Context) error
	// KeepSecretsFile creates or unlocks the encrypted secrets file, asking through ask, and
	// keeps credentials in it from now on.
	KeepSecretsFile(ctx context.Context, ask secrets.Asker) error
}

// serverFlow is a flow that keeps credentials, which opens once they have somewhere to go. It is
// the dialog its open builds, with what the dialog held before it handed over to the store.
type serverFlow struct {
	// open opens the flow's dialog, or is nil for a flow that opens nothing.
	open func(m *Model) tea.Cmd
}

// secretsCheckedMsg delivers whether the secrets store opened for a flow.
type secretsCheckedMsg struct {
	// err is why the store did not open, or nil.
	err error
	// flow is the flow that waits for the store.
	flow serverFlow
	// choice is the choice the No keyring available dialog opens with, when it opens.
	choice int
}

// secretsKeptMsg delivers the outcome of keeping credentials in the secrets file for a flow.
type secretsKeptMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the flow that waits for the store.
	flow serverFlow
	// picked reports whether the user picked the file in the No keyring available dialog.
	picked bool
}

// The secrets holder opens the store the flows keep credentials in, and the passphrase prompt
// takes the terminal the TUI hands over.
var (
	_ SecretsKeeper   = (*secrets.Holder)(nil)
	_ tea.ExecCommand = (*passphrasePrompt)(nil)
)

// keepSecretsFile hands the terminal to the passphrase prompt of the secrets file, then takes it
// back. The prompt keeps credentials in the file once it opens.
//
// Parameters:
//   - flow: the flow that opens next.
//   - picked: whether the user picked the file in the No keyring available dialog.
//
// Returns:
//   - tea.Cmd: the prompt, which delivers a secretsKeptMsg.
func (m *Model) keepSecretsFile(flow serverFlow, picked bool) tea.Cmd {
	prompt := newPassphrasePrompt(m.ctx, m.opts.Secrets.KeepSecretsFile)

	return tea.Exec(prompt, func(err error) tea.Msg {
		return secretsKeptMsg{err: err, flow: flow, picked: picked}
	})
}

// landSecretsChecked opens the flow that waited for the secrets store. A keyring that cannot be
// reached opens the No keyring available dialog in its place. A secrets file that is locked, or not
// there yet, asks for its passphrase on the terminal first. Any other failure is logged, and the
// flow opens to say why it cannot keep credentials.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command the flow or the prompt starts, or nil.
func (m *Model) landSecretsChecked(msg *secretsCheckedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		return m.openServerFlow(msg.flow)
	case errors.Is(msg.err, secrets.ErrUnavailable):
		m.openKeyring(msg.flow, msg.choice)

		return nil
	case errors.Is(msg.err, secrets.ErrLocked), errors.Is(msg.err, secrets.ErrNoFile):
		return m.keepSecretsFile(msg.flow, false)
	default:
		m.log.Warn().Err(msg.err).Msg("the secrets store did not open")

		return m.openServerFlow(msg.flow)
	}
}

// landSecretsKept opens the flow that waited for the secrets file once it opened. It reads the
// cards' details again, since credentials now go to the file. A file the user picked that did not
// open brings the No keyring available dialog back to say why. Any other failure is logged, and the
// flow opens to say the file is locked.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command the flow starts and the read of the details, or nil.
func (m *Model) landSecretsKept(msg *secretsKeptMsg) tea.Cmd {
	if msg.err == nil {
		return tea.Batch(m.openServerFlow(msg.flow), m.view.sources.Open())
	}

	m.log.Warn().Err(msg.err).Msg("could not keep credentials in the secrets file")

	if msg.picked {
		m.openKeyringFailed(msg.flow, msg.err)

		return nil
	}

	return m.openServerFlow(msg.flow)
}

// landKeyringPick carries out the No keyring available dialog's choice:
//   - the secrets file asks for its passphrase on the terminal.
//   - a retry checks the keyring again.
//   - a skip opens nothing, so the server stays disconnected.
//
// Parameters:
//   - msg: the choice.
//
// Returns:
//   - tea.Cmd: the prompt or the check, or nil.
func (m *Model) landKeyringPick(msg *keyringdialog.PickedMsg[serverFlow]) tea.Cmd {
	switch msg.Choice {
	case keyringdialog.FileControl:
		return m.keepSecretsFile(msg.Flow, true)
	case keyringdialog.RetryControl:
		return m.withSecretsChoosing(msg.Flow, keyringdialog.RetryControl)
	default:
		return nil
	}
}

// openKeyring opens the No keyring available dialog in place of a flow, in the words of the OS
// gofi runs on.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - choice: the choice the dialog opens with.
func (m *Model) openKeyring(flow serverFlow, choice int) {
	m.openDialog(keyringdialog.New(flow, choice, keyringdialog.WordsFor(runtime.GOOS)))
}

// openKeyringFailed brings the No keyring available dialog back for a flow whose secrets file did
// not open, with the encrypted file picked and the dialog saying why it did not open.
//
// Parameters:
//   - flow: the flow that opens once credentials have somewhere to go.
//   - err: why the secrets file did not open.
func (m *Model) openKeyringFailed(flow serverFlow, err error) {
	m.openDialog(keyringdialog.NewFailed(flow, keyringdialog.WordsFor(runtime.GOOS), err))
}

// openServerFlow opens a flow that keeps credentials.
//
// Parameters:
//   - flow: the flow.
//
// Returns:
//   - tea.Cmd: the command the flow starts as it opens, or nil.
func (m *Model) openServerFlow(flow serverFlow) tea.Cmd {
	if flow.open == nil {
		return nil
	}

	return flow.open(m)
}

// secretsOutcome takes in the messages of the secrets store's checks and of the No keyring
// available dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) secretsOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case secretsCheckedMsg:
		return m.landSecretsChecked(&msg), true
	case secretsKeptMsg:
		return m.landSecretsKept(&msg), true
	case keyringdialog.PickedMsg[serverFlow]:
		return m.landKeyringPick(&msg), true
	default:
		return m.themeOutcome(msg)
	}
}

// withSecrets opens a flow that keeps credentials once the secrets store is open, so the user
// types no password into a dialog whose credentials have nowhere to go. A model with nothing to
// open the store with opens the flow at once.
//
// Parameters:
//   - flow: the flow.
//
// Returns:
//   - tea.Cmd: the check, which delivers a secretsCheckedMsg, or the command the flow starts.
func (m *Model) withSecrets(flow serverFlow) tea.Cmd {
	return m.withSecretsChoosing(flow, keyringdialog.FileControl)
}

// withSecretsChoosing opens a flow that keeps credentials once the secrets store is open. A model
// with nothing to open the store with opens the flow at once. The No keyring available dialog opens
// with choice when the keyring cannot be reached. A hidden theme editor with unsaved edits refuses
// the flow before the store is asked, so no passphrase prompt takes the terminal for a dialog that
// cannot open.
//
// Parameters:
//   - flow: the flow.
//   - choice: the dialog's choice.
//
// Returns:
//   - tea.Cmd: the check, which delivers a secretsCheckedMsg, the command the flow starts, or nil
//     for a refused flow.
func (m *Model) withSecretsChoosing(flow serverFlow, choice int) tea.Cmd {
	if m.refuseFlow() {
		return nil
	}

	keeper := m.opts.Secrets
	if keeper == nil {
		return m.openServerFlow(flow)
	}

	return m.run(func(ctx context.Context) tea.Msg {
		return secretsCheckedMsg{err: keeper.CheckSecrets(ctx), flow: flow, choice: choice}
	})
}

// addFlow returns the flow that adds a source of a kind of the account dialog.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - serverFlow: the flow.
func addFlow(kind accountdialog.Kind) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd { return m.openAccountAdd(kind) }}
}

// signInFlow returns the flow that signs in to the source with key again.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - serverFlow: the flow.
func signInFlow(key string) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd { return m.openSignIn(key) }}
}

// editFlow returns the flow that opens the Edit dialog of the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - serverFlow: the flow.
func editFlow(key string) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd { return m.openEditFlow(key) }}
}

// linkFlow returns the flow that opens the dialog that links the scrobbling service named name.
//
// Parameters:
//   - name: the service.
//
// Returns:
//   - serverFlow: the flow.
func linkFlow(name string) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd {
		m.openScrobbleLink(name)

		return nil
	}}
}

// unlinkFlow returns the flow that opens the dialog that asks before the scrobbling service named
// name is unlinked.
//
// Parameters:
//   - name: the service.
//
// Returns:
//   - serverFlow: the flow.
func unlinkFlow(name string) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd {
		m.openScrobbleUnlink(name)

		return nil
	}}
}
