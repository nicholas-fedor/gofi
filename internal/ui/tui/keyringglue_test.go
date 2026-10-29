// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// keyringBoard returns the No keyring available dialog as its board shows it: for adding a
// Jellyfin server, with the encrypted file chosen.
func keyringBoard() *keyringdialog.Dialog[serverFlow] {
	return keyringdialog.New(addFlow(accountdialog.Jellyfin()), keyringdialog.FileControl,
		keyringdialog.WordsFor("linux"))
}

// keyringOnContinue returns the board's dialog with the focus on Continue and the encrypted file
// still chosen, as shift+tab leaves it.
func keyringOnContinue() *keyringdialog.Dialog[serverFlow] {
	d := keyringBoard()
	d.Key(keymap.PrevFocus, "")

	return d
}

// TestKeyringPicks covers the No keyring available dialog's choices:
//   - the secrets file asks for its passphrase on the terminal.
//   - a retry checks the keyring again. While the keyring stays out of reach, it opens the dialog
//     again with the retry picked.
//   - a skip opens nothing.
func TestKeyringPicks(t *testing.T) {
	t.Parallel()

	jellyfin := addFlow(accountdialog.Jellyfin())
	rig := gateRig(t, secrets.ErrUnavailable)

	cmd, ok := rig.model.secretsOutcome(keyringdialog.PickedMsg[serverFlow]{Flow: jellyfin, Choice: keyringdialog.FileControl})
	require.True(t, ok)
	assert.True(t, isExec(t, cmd))

	rig.send(t, keyringdialog.PickedMsg[serverFlow]{Flow: jellyfin, Choice: keyringdialog.RetryControl})

	dialog, isKeyring := rig.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, isKeyring)
	assert.Equal(t, keyringdialog.RetryControl, dialog.Choice())

	rig.model.closeDialog()
	rig.send(t, keyringdialog.PickedMsg[serverFlow]{Flow: jellyfin, Choice: keyringdialog.SkipControl})
	assert.Nil(t, rig.model.view.dialog)

	_, ok = rig.model.secretsOutcome(tea.KeyPressMsg{})
	assert.False(t, ok)
}
