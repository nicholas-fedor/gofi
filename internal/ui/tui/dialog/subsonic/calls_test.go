// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestDialogTest covers Test logging in with what the fields hold, which leaves the password in
// its field, and the status line saying the server connected, then an edit clearing the stale
// status.
func TestDialogTest(t *testing.T) {
	t.Parallel()

	adder := designtest.NewSubsonic()
	d := filledDialog(t, adder)

	d.focus.At = TestControl

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 2,104 albums", Tone: form.ToneDone}, d.status)

	require.Len(t, adder.Forms, 1)
	assert.Equal(t, "https://music.home.lan", adder.Forms[0].URL)
	assert.Equal(t, "nick", adder.Forms[0].User)
	assert.Equal(t, designtest.BoardPassword, adder.Forms[0].Password.Reveal())
	assert.Equal(t, designtest.BoardPassword, d.password.Secret().Reveal(), "a test keeps the password for the add")

	d.focus.At = UserControl
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
}

// TestDialogAdd covers the Password field's enter adding the server: the password leaves its
// field for the call and the field is wiped, a second add waits for the first, and the add that
// succeeds closes the dialog.
func TestDialogAdd(t *testing.T) {
	t.Parallel()

	adder := designtest.NewSubsonic()
	d := filledDialog(t, adder)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.password.Empty(), "the add takes the password out of its field")
	assert.True(t, d.adding)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	msg := cmd()
	assert.Equal(t, designtest.BoardPassword, adder.Forms[0].Password.Reveal())

	_, closed, ok := d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)
	assert.NotContains(t, fmt.Sprintf("%+v", msg), designtest.BoardPassword, "the outcome carries no password")
}

// TestDialogSignIn covers the dialog signing in to a server again: the sign-in goes to the
// server's key, and its outcome says so, with no album count.
func TestDialogSignIn(t *testing.T) {
	t.Parallel()

	adder := designtest.NewSubsonic()
	d := NewSignIn(deps(t, adder), boardServer())
	d.Paste(designtest.BoardPassword)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	added, ok := cmd().(signindialog.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, added.Relinked)
	assert.Equal(t, signindialog.NoCount, added.Albums)
	assert.Equal(t, designtest.ServerKey, adder.Forms[0].User, "the sign-in names the server")
}

// TestDialogFailures covers the status lines of the failures: a field left empty, a refused
// login in the dialog's own words, an outcome the dialog no longer waits for, and an add that
// fails, which leaves the dialog open with the password to type again.
func TestDialogFailures(t *testing.T) {
	t.Parallel()

	adder := designtest.NewSubsonic()
	d := New(deps(t, adder))

	d.focus.At = AddControl
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d = filledDialog(t, adder)
	adder.TestErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)
	d.focus.At = TestControl

	cmd, _ = d.Key(keymap.Enter, "")
	stale := cmd()

	d.focus.At = TestControl
	cmd, _ = d.Key(keymap.Enter, "")

	_, _, ok := d.Land(stale)
	require.True(t, ok)
	assert.Equal(t, form.ToneBusy, d.status.Tone, "an outcome the dialog no longer waits for is dropped")

	d.Land(cmd())
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.status)

	adder.AddErr = secrets.ErrNotOpen
	d.focus.At = AddControl
	cmd, _ = d.Key(keymap.Enter, "")

	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.False(t, d.adding)
	assert.Equal(t, form.Status{Text: "No secrets store to keep the credentials in", Tone: form.ToneFailed}, d.status)

	_, closed, ok = d.Land(signindialog.ServerAddedMsg{Err: nil, Conn: source.Connection{}, Owner: d, Albums: 0, Gen: d.gen - 1})
	assert.True(t, ok)
	assert.False(t, closed, "an add the dialog no longer waits for closes nothing")
}

// TestEditSave covers Save: an empty name or address is refused without a call, a save sends
// the name, address, user and password and wipes the password, one save runs at a time, a
// refused name says so in the edit dialogs' words, and a save that works closes the dialog.
func TestEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	d.name = form.NewInput(" ")
	d.focus.At = editSaveControl
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name, d.url = form.NewInput(" Home "), form.NewInput("")
	assert.Nil(t, d.save())
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput("https://music.home.lan")
	d.password.Insert(designtest.BoardPassword)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, "Home", subsonic.MethodPassword,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Text[signin.FieldURL] == "https://music.home.lan" && in.Text[signin.FieldUser] == "nick" &&
				in.Secrets[signin.FieldPassword].Reveal() == designtest.BoardPassword
		})).Return(source.Connection{}, accounts.ErrExists).Once()

	save := d.save()
	assert.True(t, d.password.Empty(), "the password leaves its field")
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, d.save(), "one save at a time")
	assert.False(t, designtest.Landed(t, d, save))
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, "Home", subsonic.MethodPassword, mock.Anything).
		Return(source.Connection{}, nil).Once()

	d.focus.At = editPasswordControl
	cmd, _ = d.press()
	assert.True(t, designtest.Landed(t, d, cmd), "a saved edit closes the dialog")
}

// TestEditTest covers Test, which logs in as the edit would and says what the server reported or
// why the login failed, and drops an outcome it no longer waits for.
func TestEditTest(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	editor.EXPECT().TestEdit(mock.Anything, designtest.ServerKey, subsonic.MethodPassword, mock.Anything).
		Return(signin.Result{Summary: "Navidrome 0.58", Albums: 1}, nil).Once()

	d.focus.At = editTestControl
	cmd, _ := d.press()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.False(t, designtest.Landed(t, d, cmd))
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 1 album", Tone: form.ToneDone}, d.status)

	editor.EXPECT().TestEdit(mock.Anything, designtest.ServerKey, subsonic.MethodPassword, mock.Anything).
		Return(signin.Result{}, subsonic.ErrBadCredentials).Once()

	stale := d.test()
	assert.False(t, designtest.Landed(t, d, d.test()))
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.status)
	assert.NotNil(t, stale)

	d.focus.At = editCancelControl
	_, closed := d.press()
	assert.True(t, closed)
}
