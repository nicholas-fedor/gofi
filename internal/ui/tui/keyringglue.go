// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"runtime"

	tea "charm.land/bubbletea/v2"

	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
)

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
