// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// boardServer returns the Navidrome server the Sources board lists, by key and name.
//
// Returns:
//   - Source: the server.
func boardServer() Source {
	return Source{Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic}
}

// subsonicEdit returns the Edit dialog of the board's Navidrome server with editor, its address
// and user filled in.
//
// Parameters:
//   - t: the test.
//   - editor: tests and saves the edit.
//
// Returns:
//   - *subsonicEditDialog: the dialog.
func subsonicEdit(t *testing.T, editor SourceEditor) *subsonicEditDialog {
	t.Helper()

	src := boardServer()

	return newSubsonicEdit(editor, testRun(t), &src, serverDetails{url: "https://music.home.lan", user: "nick"})
}

// editKeys hands each key to an edit dialog.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - keys: the keys.
func editKeys(t *testing.T, d dialog.Dialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		d.Key(key, text)
	}
}

// dialogLanded runs cmd, hands its message to the dialog, and returns whether the dialog closed and
// took it.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - cmd: the call.
//
// Returns:
//   - bool: whether the dialog closed.
func dialogLanded(t *testing.T, d dialog.Dialog, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)

	return closed
}

// TestNewSubsonicEdit covers the dialog as it opens: titled Edit and the server's name, its name,
// address and user filled in, the password empty, and the focus on the name.
func TestNewSubsonicEdit(t *testing.T) {
	t.Parallel()

	d := subsonicEdit(t, nil)

	assert.Equal(t, "Edit Navidrome", d.title)
	assert.Equal(t, boardServerName, d.name.Text())
	assert.Equal(t, "https://music.home.lan", d.url.Text())
	assert.Equal(t, "nick", d.user.Text())
	assert.True(t, d.password.Empty())
	assert.True(t, d.password.Masked())
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, form.Gaps(subsonicEditFields), d.Gaps())
}

// TestSubsonicEditKeys covers the keys: enter moves on from the name, the address and the user,
// typing edits the field in focus and clears the status line, a paste goes into it, the focus
// keys move it, and esc closes the dialog.
func TestSubsonicEditKeys(t *testing.T) {
	t.Parallel()

	d := subsonicEdit(t, nil)
	d.status = form.Status{Text: missingCopy + nameWhatCopy, Tone: form.ToneFailed}

	editKeys(t, d, keymap.Backspace, "x")
	assert.Equal(t, "Navidromx", d.name.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone)

	editKeys(t, d, keymap.Enter, keymap.Enter, keymap.Enter)
	assert.Same(t, &d.password, d.field())

	d.Paste("secret")
	assert.Equal(t, "secret", d.password.Text())

	editKeys(t, d, keymap.NextFocus)
	assert.Nil(t, d.field(), "Test takes no text")
	d.Paste("ignored")

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
	assert.True(t, d.password.Empty())
}

// TestSubsonicEditSave covers Save: an empty name or address is refused without a call, a save
// sends the name, address, user and password and wipes the password, one save runs at a time,
// a refused name says so in the edit dialogs' words, and a save that works closes the dialog.
func TestSubsonicEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := subsonicEdit(t, editor)

	d.name = form.NewInput(" ")
	d.focus.At = subsonicEditSaveControl
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name, d.url = form.NewInput(" Home "), form.NewInput("")
	assert.Nil(t, d.save())
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput("https://music.home.lan")
	d.password.Insert(boardPassword)

	editor.EXPECT().EditSubsonic(mock.Anything, designtest.ServerKey, "Home", mock.MatchedBy(func(edit *subsonic.Edit) bool {
		return edit.URL == "https://music.home.lan" && edit.User == "nick" && edit.Password.Reveal() == boardPassword
	})).Return(accounts.Connection{}, accounts.ErrExists).Once()

	save := d.save()
	assert.True(t, d.password.Empty(), "the password leaves its field")
	assert.Equal(t, form.Status{Text: savingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, d.save(), "one save at a time")
	assert.False(t, dialogLanded(t, d, save))
	assert.Equal(t, form.Status{Text: nameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().EditSubsonic(mock.Anything, designtest.ServerKey, "Home", mock.Anything).
		Return(accounts.Connection{}, nil).Once()

	d.focus.At = subsonicEditPasswordControl
	cmd, _ = d.press()
	assert.True(t, dialogLanded(t, d, cmd), "a saved edit closes the dialog")
}

// TestSubsonicEditTest covers Test, which logs in as the edit would and says what the server
// reported or why the login failed, and drops an outcome it no longer waits for.
func TestSubsonicEditTest(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := subsonicEdit(t, editor)

	editor.EXPECT().TestSubsonicEdit(mock.Anything, designtest.ServerKey, mock.Anything).
		Return(subsonic.Login{Software: subsonic.Software{Type: "navidrome", Version: "0.58"}, Albums: 1}, nil).Once()

	d.focus.At = subsonicEditTestControl
	cmd, _ := d.press()
	assert.Equal(t, form.Status{Text: connectingCopy, Tone: form.ToneBusy}, d.status)
	assert.False(t, dialogLanded(t, d, cmd))
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 1 album", Tone: form.ToneDone}, d.status)

	editor.EXPECT().TestSubsonicEdit(mock.Anything, designtest.ServerKey, mock.Anything).
		Return(subsonic.Login{}, subsonic.ErrBadCredentials).Once()

	stale := d.test()
	assert.False(t, dialogLanded(t, d, d.test()))
	assert.Equal(t, form.Status{Text: wrongLoginCopy, Tone: form.ToneFailed}, d.status)

	_, _, ok := d.Land(sourceEditedMsg{err: errors.New("late"), owner: d, conn: accounts.Connection{}, gen: 0})
	assert.True(t, ok, "an old outcome is the dialog's")
	assert.NotNil(t, stale)

	_, _, ok = d.Land(sourceEditedMsg{err: nil, owner: nil, conn: accounts.Connection{}, gen: d.gen})
	assert.False(t, ok, "another dialog's outcome")

	d.focus.At = subsonicEditCancelControl
	_, closed := d.press()
	assert.True(t, closed)
}
