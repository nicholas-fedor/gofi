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
)

// typeInto types text into the dialog one key press at a time.
func typeInto(d *subsonicDialog, text string) {
	for _, char := range text {
		d.key(string(char), string(char))
	}
}

// filledDialog returns the dialog with the board's address, user and password typed in, over
// adder, with the focus on the password.
func filledDialog(t *testing.T, adder *fakeAdder) *subsonicDialog {
	t.Helper()

	d := newSubsonicDialog(adder, testRun(t))

	typeInto(d, "https://music.home.lan")
	d.key(keymap.Enter, "")
	typeInto(d, "nick")
	d.key(keymap.NextFocus, "")
	d.paste(boardPassword)

	require.Equal(t, subsonicPasswordControl, d.focus.at)

	return d
}

// TestSubsonicDialogTest covers Test logging in with what the fields hold, which leaves the
// password in its field, and the status line saying the server connected, then an edit
// clearing the stale status.
func TestSubsonicDialogTest(t *testing.T) {
	t.Parallel()

	adder := newFakeAdder()
	d := filledDialog(t, adder)

	d.focus.at = subsonicTestControl

	cmd, closed := d.key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, flowStatus{text: connectingCopy, tone: toneBusy}, d.status)

	_, closed, ok := d.land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: "Connected · Navidrome 0.58 · 2,104 albums", tone: toneDone}, d.status)

	require.Len(t, adder.forms, 1)
	assert.Equal(t, "https://music.home.lan", adder.forms[0].url)
	assert.Equal(t, "nick", adder.forms[0].user)
	assert.Equal(t, boardPassword, adder.forms[0].password.Reveal())
	assert.Equal(t, boardPassword, string(d.password.runes), "a test keeps the password for the add")

	d.focus.at = subsonicUserControl
	d.key(backspaceKey, "")
	assert.Equal(t, flowStatus{text: "", tone: toneNone}, d.status)
}

// TestSubsonicDialogAdd covers the Password field's enter adding the server: the password
// leaves its field for the call and the field is wiped, a second add waits for the first, and
// the add that succeeds closes the dialog.
func TestSubsonicDialogAdd(t *testing.T) {
	t.Parallel()

	adder := newFakeAdder()
	d := filledDialog(t, adder)

	cmd, closed := d.key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.password.empty(), "the add takes the password out of its field")
	assert.True(t, d.adding)

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	msg := cmd()
	assert.Equal(t, boardPassword, adder.forms[0].password.Reveal())

	_, closed, ok := d.land(msg)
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

	d.focus.at = subsonicAddControl
	cmd, _ := d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the server URL", tone: toneFailed}, d.status)

	d = filledDialog(t, adder)
	adder.testErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)
	d.focus.at = subsonicTestControl

	cmd, _ = d.key(keymap.Enter, "")
	stale := cmd()

	d.focus.at = subsonicTestControl
	cmd, _ = d.key(keymap.Enter, "")

	_, _, ok := d.land(stale)
	require.True(t, ok)
	assert.Equal(t, toneBusy, d.status.tone, "an outcome the dialog no longer waits for is dropped")

	d.land(cmd())
	assert.Equal(t, flowStatus{text: wrongLoginCopy, tone: toneFailed}, d.status)

	adder.addErr = errNoSecrets
	d.focus.at = subsonicAddControl
	cmd, _ = d.key(keymap.Enter, "")

	_, closed, _ := d.land(cmd())
	assert.False(t, closed)
	assert.False(t, d.adding)
	assert.Equal(t, flowStatus{text: noSecretsCopy, tone: toneFailed}, d.status)

	_, closed, ok = d.land(serverAddedMsg{err: nil, conn: accounts.Connection{}, owner: d, albums: 0, gen: d.gen - 1})
	assert.True(t, ok)
	assert.False(t, closed, "an add the dialog no longer waits for closes nothing")
}

// TestSubsonicDialogKeys covers the keys that close the dialog, esc and Cancel, the focus
// moving round its controls, and keys on a button typing nothing.
func TestSubsonicDialogKeys(t *testing.T) {
	t.Parallel()

	d := newSubsonicDialog(newFakeAdder(), testRun(t))

	_, closed := d.key(keymap.Esc, "")
	assert.True(t, closed)

	d.key(keymap.PrevFocus, "")
	assert.Equal(t, subsonicAddControl, d.focus.at)
	d.key(keymap.PrevFocus, "")
	assert.Equal(t, subsonicCancelControl, d.focus.at)

	d.key("x", "x")
	d.paste("pasted")
	assert.True(t, d.url.empty())

	_, closed = d.key(keymap.Enter, "")
	assert.True(t, closed)

	_, _, ok := d.land(stateMsg{})
	assert.False(t, ok)

	d.paste("pasted")
	d.release()
	assert.True(t, d.password.empty())
}
