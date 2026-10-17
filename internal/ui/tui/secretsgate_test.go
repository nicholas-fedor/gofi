// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"

	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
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
	rig.model.opts.Jellyfin, rig.model.opts.Plex = designtest.NewJellyfin(t), designtest.NewPlex(t)

	return rig
}

// isExec reports whether a command hands the terminal over, as tea.Exec does.
func isExec(t *testing.T, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	return strings.Contains(typeName(cmd()), "execMsg")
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
		{name: "navidrome", flow: serverFlow{key: "", kind: flowNavidrome}, want: &subsonicdialog.Dialog{}},
		{name: "jellyfin", flow: serverFlow{key: "", kind: flowJellyfin}, want: &jellyfindialog.Dialog{}},
		{name: "plex", flow: serverFlow{key: "", kind: flowPlex}, want: &plexdialog.Dialog{}},
		{name: "sign in", flow: serverFlow{key: "zed:9", kind: flowSignIn}, want: &subsonicdialog.Dialog{}},
		{name: "unknown", flow: serverFlow{key: "", kind: 0}, want: nil},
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
			direct.model.opts.Jellyfin, direct.model.opts.Plex = designtest.NewJellyfin(t), designtest.NewPlex(t)
			direct.model.withSecrets(tt.flow)
			assert.IsType(t, tt.want, direct.model.view.dialog, "a model without a keeper opens it at once")
		})
	}
}

// TestWithSecretsFails covers a keyring that cannot be reached opening the No keyring available
// dialog in the flow's place, a locked secrets file or none asking for its passphrase on the
// terminal, and any other failure being logged and opening the flow to say why.
func TestWithSecretsFails(t *testing.T) {
	t.Parallel()

	jellyfin := serverFlow{key: "", kind: flowJellyfin}

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	rig.send(t, rig.model.withSecrets(jellyfin)())

	dialog, ok := rig.model.view.dialog.(*keyringDialog)
	require.True(t, ok)
	assert.Equal(t, jellyfin, dialog.flow)
	assert.Equal(t, form.Status{Text: keyringWordsFor(runtime.GOOS).status, Tone: form.ToneFailed}, dialog.status)

	for _, err := range []error{secrets.ErrLocked, secrets.ErrNoFile} {
		rig = gateRig(t, err)
		cmd := rig.model.landSecretsChecked(&secretsCheckedMsg{err: err, flow: jellyfin, choice: 0})
		assert.True(t, isExec(t, cmd), "%v asks for the passphrase", err)
		assert.Nil(t, rig.model.view.dialog)
	}

	rig = gateRig(t, errFake)
	rig.send(t, rig.model.withSecrets(jellyfin)())
	assert.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)
	assert.Contains(t, rig.log.String(), "the secrets store did not open")
}

// TestKeyringPicks covers the No keyring available dialog's choices: the secrets file asks for
// its passphrase on the terminal, a retry checks the keyring again and opens the dialog again
// with the retry picked while the keyring stays out of reach, and a skip opens nothing.
func TestKeyringPicks(t *testing.T) {
	t.Parallel()

	jellyfin := serverFlow{key: "", kind: flowJellyfin}
	rig := gateRig(t, secrets.ErrUnavailable)

	cmd, ok := rig.model.secretsOutcome(keyringPickedMsg{flow: jellyfin, choice: keyringFileControl})
	require.True(t, ok)
	assert.True(t, isExec(t, cmd))

	rig.send(t, keyringPickedMsg{flow: jellyfin, choice: keyringRetryControl})

	dialog, isKeyring := rig.model.view.dialog.(*keyringDialog)
	require.True(t, isKeyring)
	assert.Equal(t, keyringRetryControl, dialog.choice)

	rig.model.closeDialog()
	rig.send(t, keyringPickedMsg{flow: jellyfin, choice: keyringSkipControl})
	assert.Nil(t, rig.model.view.dialog)

	_, ok = rig.model.secretsOutcome(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestSecretsKept covers the secrets file opening the flow that waited for it, a file the user
// picked that did not open bringing the No keyring available dialog back to say why, and a
// locked file that stayed locked opening the flow, which says the file is locked.
func TestSecretsKept(t *testing.T) {
	t.Parallel()

	jellyfin := serverFlow{key: "", kind: flowJellyfin}

	rig := gateRig(t, nil)
	rig.send(t, secretsKeptMsg{err: nil, flow: jellyfin, picked: true})
	assert.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)

	rig = gateRig(t, nil)
	rig.send(t, secretsKeptMsg{
		err: fmt.Errorf("use secrets file: %w", session.ErrPassphraseMismatch), flow: jellyfin,
		picked: true,
	})

	dialog, ok := rig.model.view.dialog.(*keyringDialog)
	require.True(t, ok)
	assert.Equal(t, form.Status{Text: "The passphrases do not match", Tone: form.ToneFailed}, dialog.status)
	assert.Equal(t, keyringFileControl, dialog.choice)
	assert.Contains(t, rig.log.String(), "could not keep credentials in the secrets file")

	rig = gateRig(t, nil)
	rig.send(t, secretsKeptMsg{err: secrets.ErrWrongPassphrase, flow: jellyfin, picked: false})
	assert.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)
}
