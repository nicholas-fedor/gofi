// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// errGate is a failure of the store that is none of the ones the gate tells apart.
var errGate = errors.New("database locked")

// waitingMsg is the ask a flow gives the gate.
type waitingMsg struct{}

// fakeKeeper is a secrets store that answers checks with err.
type fakeKeeper struct {
	// err is what every check returns.
	err error
}

// CheckSecrets returns the fake's error.
//
// Returns:
//   - error: the fake's error.
func (f *fakeKeeper) CheckSecrets(context.Context) error {
	return f.err
}

// KeepSecretsFile keeps nothing, since the tests never hand the terminal over.
//
// Returns:
//   - error: always nil.
func (*fakeKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	return nil
}

// testRuntime returns a runtime whose work runs at once under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *dialog.Runtime: the runtime.
func testRuntime(t *testing.T) *dialog.Runtime {
	t.Helper()

	return &dialog.Runtime{Ctx: t.Context(), Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}}
}

// delivered returns what a command delivers, running a batch's commands in order.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - []tea.Msg: the messages, or one exec command's type name for a prompt.
func delivered(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()

	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}

	var all []tea.Msg

	for _, each := range batch {
		all = append(all, delivered(each)...)
	}

	return all
}

// isPrompt reports whether a command releases the terminal to a prompt.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - bool: whether it does.
func isPrompt(cmd tea.Cmd) bool {
	return cmd != nil && reflect.TypeOf(cmd()).String() == "tea.execMsg"
}

// TestGateOpen covers the gate's asks:
//   - a refused flow starts no command.
//   - a TUI with no store delivers the ask at once.
//   - an open store delivers it once checked.
//   - an ask with a failure of its own is answered as a failed check.
//
// The gate's own ask opens the No keyring available dialog, or the one that says why the file did
// not open.
func TestGateOpen(t *testing.T) {
	t.Parallel()

	rt := testRuntime(t)
	gated := ask.SecretsMsg{Then: waitingMsg{}, Err: nil}

	_, cmd, ok := Spec(Deps{Keeper: &fakeKeeper{}, Refused: func() bool { return true }}).Open(rt, gated)
	require.True(t, ok)
	assert.Nil(t, cmd, "a refused flow asks nothing")

	_, cmd, _ = Spec(Deps{Keeper: nil, Refused: nil}).Open(rt, gated)
	assert.Equal(t, []tea.Msg{waitingMsg{}}, delivered(cmd))

	spec := Spec(Deps{Keeper: &fakeKeeper{}, Refused: nil})

	_, cmd, _ = spec.Open(rt, gated)

	checked, isChecked := cmd().(checkedMsg)
	require.True(t, isChecked)
	require.NoError(t, checked.err)

	_, cmd, _ = spec.Open(rt, ask.SecretsMsg{Then: waitingMsg{}, Err: secrets.ErrUnavailable})
	assert.Equal(t, []tea.Msg{askMsg{err: nil, then: waitingMsg{}, choice: fileControl}}, delivered(cmd))

	opened, _, ok := spec.Open(rt, askMsg{err: nil, then: waitingMsg{}, choice: retryControl})
	require.True(t, ok)

	keyring, isKeyring := opened.(*noKeyring[tea.Msg])
	require.True(t, isKeyring)
	assert.Equal(t, retryControl, keyring.choice)
	assert.Equal(t, tea.Msg(waitingMsg{}), keyring.flow)
	assert.Equal(t, form.Status{Text: wordsFor(runtime.GOOS).Status, Tone: form.ToneFailed}, keyring.status,
		"the dialog names the keyring in this OS's words")

	opened, _, _ = spec.Open(rt, askMsg{err: secrets.ErrPassphraseMismatch, then: waitingMsg{}, choice: fileControl})

	failed, isKeyring := opened.(*noKeyring[tea.Msg])
	require.True(t, isKeyring)
	assert.Equal(t, "The passphrases do not match", failed.status.Text)

	_, _, ok = spec.Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestGateLand covers the gate's outcomes:
//   - a check that opened delivers the ask.
//   - an unavailable keyring delivers the ask that opens the dialog.
//   - a locked or missing file starts the passphrase prompt.
//   - any other failure is logged with the ask delivered.
//   - a file that opened delivers the ask and tells the views credentials go there.
//   - a file the user picked that did not open brings the dialog back, and any other file's failure
//     delivers the ask.
//   - a prompt the user left delivers nothing.
//   - the dialog's file choice starts the passphrase prompt, its retry checks again, and its skip
//     delivers nothing.
func TestGateLand(t *testing.T) {
	t.Parallel()

	rt := testRuntime(t)
	land := Spec(Deps{Keeper: &fakeKeeper{err: secrets.ErrUnavailable}, Refused: nil}).Land
	waiting := waitingMsg{}

	cmd, ok := land(rt, checkedMsg{err: nil, then: waiting, choice: fileControl})
	require.True(t, ok)
	assert.Equal(t, []tea.Msg{waiting}, delivered(cmd))

	cmd, _ = land(rt, checkedMsg{err: fmt.Errorf("open: %w", secrets.ErrUnavailable), then: waiting, choice: retryControl})
	assert.Equal(t, []tea.Msg{askMsg{err: nil, then: waiting, choice: retryControl}}, delivered(cmd))

	for _, err := range []error{secrets.ErrLocked, secrets.ErrNoFile} {
		cmd, _ = land(rt, checkedMsg{err: err, then: waiting, choice: fileControl})
		assert.True(t, isPrompt(cmd), "%v asks for the passphrase", err)
	}

	cmd, _ = land(rt, checkedMsg{err: errGate, then: waiting, choice: fileControl})
	assert.Equal(t, []tea.Msg{ask.LogMsg{Err: errGate, Msg: "the secrets store did not open"}, waiting}, delivered(cmd))

	cmd, _ = land(rt, keptMsg{err: nil, then: waiting, picked: true})
	assert.Equal(t, []tea.Msg{waiting, ask.StoreChangedMsg{}}, delivered(cmd))

	cmd, _ = land(rt, keptMsg{err: secrets.ErrPassphraseMismatch, then: waiting, picked: true})
	assert.Equal(t, []tea.Msg{
		ask.LogMsg{Err: secrets.ErrPassphraseMismatch, Msg: "could not keep credentials in the secrets file"},
		askMsg{err: secrets.ErrPassphraseMismatch, then: waiting, choice: fileControl},
	}, delivered(cmd))

	cmd, _ = land(rt, keptMsg{err: secretstest.WrongPassphrase(t), then: waiting, picked: false})
	assert.Equal(t, waiting, delivered(cmd)[1], "a file the user did not pick opens the flow to say it is locked")

	cmd, ok = land(rt, keptMsg{err: fmt.Errorf("ask: %w", context.Canceled), then: waiting, picked: true})
	assert.True(t, ok)
	assert.Nil(t, cmd, "nobody waits for the store once the user left at the prompt")

	cmd, _ = land(rt, pickedMsg[tea.Msg]{Flow: waiting, Choice: fileControl})
	assert.True(t, isPrompt(cmd))

	cmd, _ = land(rt, pickedMsg[tea.Msg]{Flow: waiting, Choice: retryControl})

	again, isChecked := cmd().(checkedMsg)
	require.True(t, isChecked)
	assert.Equal(t, retryControl, again.choice)

	cmd, ok = land(rt, pickedMsg[tea.Msg]{Flow: waiting, Choice: skipControl})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = land(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestGateLandWithoutStore covers the dialog's choices in a TUI with no store.
//
// Its retry and its file each deliver the waiting ask.
func TestGateLandWithoutStore(t *testing.T) {
	t.Parallel()

	rt := testRuntime(t)
	land := Spec(Deps{Keeper: nil, Refused: nil}).Land
	waiting := waitingMsg{}

	for _, choice := range []int{retryControl, fileControl} {
		cmd, ok := land(rt, pickedMsg[tea.Msg]{Flow: waiting, Choice: choice})
		require.True(t, ok)
		assert.Equal(t, []tea.Msg{waiting}, delivered(cmd), "choice %d", choice)
	}
}
