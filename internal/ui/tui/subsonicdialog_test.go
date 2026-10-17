// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// typeInto types text into the dialog one key press at a time.
func typeInto(d *subsonicDialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// filledDialog returns the dialog with the board's address, user and password typed in, over
// adder, with the focus on the password.
func filledDialog(t *testing.T, adder *fakeAdder) *subsonicDialog {
	t.Helper()

	d := newSubsonicDialog(adder, testRun(t))

	typeInto(d, "https://music.home.lan")
	d.Key(keymap.Enter, "")
	typeInto(d, "nick")
	d.Key(keymap.NextFocus, "")
	d.Paste(boardPassword)

	require.Equal(t, subsonicPasswordControl, d.focus.At)

	return d
}

// TestSubsonicDialogTest covers Test logging in with what the fields hold, which leaves the
// password in its field, and the status line saying the server connected, then an edit
// clearing the stale status.
func TestSubsonicDialogTest(t *testing.T) {
	t.Parallel()

	adder := newFakeAdder()
	d := filledDialog(t, adder)

	d.focus.At = subsonicTestControl

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: connectingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 2,104 albums", Tone: form.ToneDone}, d.status)

	require.Len(t, adder.forms, 1)
	assert.Equal(t, "https://music.home.lan", adder.forms[0].url)
	assert.Equal(t, "nick", adder.forms[0].user)
	assert.Equal(t, boardPassword, adder.forms[0].password.Reveal())
	assert.Equal(t, boardPassword, d.password.Secret().Reveal(), "a test keeps the password for the add")

	d.focus.At = subsonicUserControl
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
}

// TestSubsonicDialogAdd covers the Password field's enter adding the server: the password
// leaves its field for the call and the field is wiped, a second add waits for the first, and
// the add that succeeds closes the dialog.
func TestSubsonicDialogAdd(t *testing.T) {
	t.Parallel()

	adder := newFakeAdder()
	d := filledDialog(t, adder)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.password.Empty(), "the add takes the password out of its field")
	assert.True(t, d.adding)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	msg := cmd()
	assert.Equal(t, boardPassword, adder.forms[0].password.Reveal())

	_, closed, ok := d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)
	assert.NotContains(t, fmt.Sprintf("%+v", msg), boardPassword, "the outcome carries no password")
}

// TestSubsonicDialogFailures covers the status lines of the failures: a field left empty, a
// refused login in the dialog's own words, an outcome the dialog no longer waits for, and an
// add that fails, which leaves the dialog open with the password to type again.
func TestSubsonicDialogFailures(t *testing.T) {
	t.Parallel()

	adder := newFakeAdder()
	d := newSubsonicDialog(adder, testRun(t))

	d.focus.At = subsonicAddControl
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d = filledDialog(t, adder)
	adder.testErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)
	d.focus.At = subsonicTestControl

	cmd, _ = d.Key(keymap.Enter, "")
	stale := cmd()

	d.focus.At = subsonicTestControl
	cmd, _ = d.Key(keymap.Enter, "")

	_, _, ok := d.Land(stale)
	require.True(t, ok)
	assert.Equal(t, form.ToneBusy, d.status.Tone, "an outcome the dialog no longer waits for is dropped")

	d.Land(cmd())
	assert.Equal(t, form.Status{Text: wrongLoginCopy, Tone: form.ToneFailed}, d.status)

	adder.addErr = errNoSecrets
	d.focus.At = subsonicAddControl
	cmd, _ = d.Key(keymap.Enter, "")

	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.False(t, d.adding)
	assert.Equal(t, form.Status{Text: noSecretsCopy, Tone: form.ToneFailed}, d.status)

	_, closed, ok = d.Land(serverAddedMsg{err: nil, conn: accounts.Connection{}, owner: d, albums: 0, gen: d.gen - 1})
	assert.True(t, ok)
	assert.False(t, closed, "an add the dialog no longer waits for closes nothing")
}

// TestSubsonicDialogKeys covers the keys that close the dialog, esc and Cancel, the focus
// moving round its controls, and keys on a button typing nothing.
func TestSubsonicDialogKeys(t *testing.T) {
	t.Parallel()

	d := newSubsonicDialog(newFakeAdder(), testRun(t))

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, subsonicAddControl, d.focus.At)
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, subsonicCancelControl, d.focus.At)

	d.Key("x", "x")
	d.Paste("pasted")
	assert.True(t, d.url.Empty())

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	_, _, ok := d.Land(stateMsg{})
	assert.False(t, ok)

	d.Paste("pasted")
	d.Release()
	assert.True(t, d.password.Empty())
}
