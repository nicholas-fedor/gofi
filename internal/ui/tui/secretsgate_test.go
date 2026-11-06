// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fakeKeeper is a secrets store that answers checks with err.
type fakeKeeper struct {
	// err is what every check returns.
	err error
}

// CheckSecrets returns the fake's error.
func (f *fakeKeeper) CheckSecrets(context.Context) error {
	return f.err
}

// KeepSecretsFile keeps nothing, since the tests never hand the terminal over.
func (f *fakeKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	return nil
}

// gateRig returns a flow rig whose model checks the secrets store with a fake that answers with
// err, and fake sign-ins for Jellyfin and Plex.
func gateRig(t *testing.T, err error) *flowRig {
	t.Helper()

	rig := newFlowRig(t, false)
	rig.model.opts.Secrets = &fakeKeeper{err: err}

	return rig
}

// isExec reports whether a command hands the terminal over, as tea.Exec does.
func isExec(t *testing.T, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	return strings.Contains(typeName(cmd()), "execMsg")
}

// opened returns the account dialog a flow opens, as it draws, on a model with nothing to check the
// secrets store with. A test tells the dialog by its title.
//
// Parameters:
//   - t: the test.
//   - flow: the flow.
//
// Returns:
//   - string: the dialog's text, or "" when the flow opens no account dialog.
func opened(t *testing.T, flow serverFlow) string {
	t.Helper()

	rig := newFlowRig(t, false)
	rig.model.openServerFlow(flow)

	dlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	if !ok {
		return ""
	}

	return drawnDialog(t, dlg)
}

// TestWithSecretsOpensFlows covers each flow that keeps credentials opening once the secrets
// store opened, and at once for a model with nothing to check the store with.
func TestWithSecretsOpensFlows(t *testing.T) {
	t.Parallel()

	// tests lists each flow and the dialog it opens.
	tests := []struct {
		// want is the dialog.
		want dialog.Dialog
		// name names the case.
		name string
		// flow is the flow.
		flow serverFlow
	}{
		{name: "navidrome", flow: addFlow(accountdialog.Subsonic()), want: &accountdialog.Dialog{}},
		{name: "jellyfin", flow: addFlow(accountdialog.Jellyfin()), want: &accountdialog.Dialog{}},
		{name: "plex", flow: addFlow(accountdialog.Plex()), want: &accountdialog.Dialog{}},
		{name: "sign in", flow: signInFlow("zed:9"), want: &accountdialog.Dialog{}},
		{name: "none", flow: serverFlow{open: nil}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := gateRig(t, nil)
			_, _ = rig.model.Update(rig.model.withSecrets(tt.flow)())

			if tt.want == nil {
				assert.Nil(t, rig.model.view.dialog)

				return
			}

			assert.IsType(t, tt.want, rig.model.view.dialog)

			direct := newFlowRig(t, false)
			direct.model.withSecrets(tt.flow)
			assert.IsType(t, tt.want, direct.model.view.dialog, "a model without a keeper opens it at once")
		})
	}
}

// TestWithSecretsFails covers a keyring that cannot be reached opening the No keyring available
// dialog in the flow's place. A locked secrets file or none asks for its passphrase on the
// terminal. Any other failure is logged and opens the flow to say why.
func TestWithSecretsFails(t *testing.T) {
	t.Parallel()

	jellyfin := addFlow(accountdialog.Jellyfin())

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	rig.send(t, rig.model.withSecrets(jellyfin)())

	dialog, ok := rig.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, ok)
	assert.Contains(t, opened(t, dialog.Flow()), accountdialog.Jellyfin().Title)
	assert.Equal(t, form.Status{Text: keyringdialog.WordsFor(runtime.GOOS).Status, Tone: form.ToneFailed}, dialog.Status())

	for _, err := range []error{secrets.ErrLocked, secrets.ErrNoFile} {
		rig = gateRig(t, err)
		cmd := rig.model.landSecretsChecked(&secretsCheckedMsg{err: err, flow: jellyfin, choice: 0})
		assert.True(t, isExec(t, cmd), "%v asks for the passphrase", err)
		assert.Nil(t, rig.model.view.dialog)
	}

	rig = gateRig(t, errFake)
	rig.send(t, rig.model.withSecrets(jellyfin)())
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)
	assert.Contains(t, rig.log.String(), "the secrets store did not open")
}

// TestSecretsKept covers the secrets file opening the flow that waited for it. A file the user
// picked that did not open brings the No keyring available dialog back to say why. A locked file
// that stayed locked opens the flow, which says the file is locked.
func TestSecretsKept(t *testing.T) {
	t.Parallel()

	jellyfin := addFlow(accountdialog.Jellyfin())

	rig := gateRig(t, nil)
	rig.send(t, secretsKeptMsg{err: nil, flow: jellyfin, picked: true})
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig = gateRig(t, nil)
	rig.send(t, secretsKeptMsg{
		err: fmt.Errorf("use secrets file: %w", secrets.ErrPassphraseMismatch), flow: jellyfin,
		picked: true,
	})

	dialog, ok := rig.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, ok)
	assert.Equal(t, form.Status{Text: "The passphrases do not match", Tone: form.ToneFailed}, dialog.Status())
	assert.Equal(t, keyringdialog.FileControl, dialog.Choice())
	assert.Contains(t, rig.log.String(), "could not keep credentials in the secrets file")

	rig = gateRig(t, nil)
	rig.send(t, secretsKeptMsg{err: secrets.ErrWrongPassphrase, flow: jellyfin, picked: false})
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)
}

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
