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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// boardServer returns the Navidrome server the Sources board lists, by key and name.
//
// Returns:
//   - Source: the server.
func boardServer() Source {
	return Source{Key: boardServerKey, Name: boardServerName, Kind: accounts.KindSubsonic}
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
func editKeys(t *testing.T, d flowDialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		d.key(key, text)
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
func dialogLanded(t *testing.T, d flowDialog, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	_, closed, ok := d.land(cmd())
	require.True(t, ok)

	return closed
}

// TestNewSubsonicEdit covers the dialog as it opens: titled Edit and the server's name, its name,
// address and user filled in, the password empty, and the focus on the name.
func TestNewSubsonicEdit(t *testing.T) {
	t.Parallel()

	d := subsonicEdit(t, nil)

	assert.Equal(t, "Edit Navidrome", d.title)
	assert.Equal(t, boardServerName, d.name.text())
	assert.Equal(t, "https://music.home.lan", d.url.text())
	assert.Equal(t, "nick", d.user.text())
	assert.True(t, d.password.empty())
	assert.True(t, d.password.masked)
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, formGaps(subsonicEditFields), d.gaps())
}

// TestSubsonicEditKeys covers the keys: enter moves on from the name, the address and the user,
// typing edits the field in focus and clears the status line, a paste goes into it, the focus
// keys move it, and esc closes the dialog.
func TestSubsonicEditKeys(t *testing.T) {
	t.Parallel()

	d := subsonicEdit(t, nil)
	d.status = flowStatus{text: missingCopy + nameWhatCopy, tone: toneFailed}

	editKeys(t, d, backspaceKey, "x")
	assert.Equal(t, "Navidromx", d.name.text())
	assert.Equal(t, toneNone, d.status.tone)

	editKeys(t, d, keymap.Enter, keymap.Enter, keymap.Enter)
	assert.Same(t, &d.password, d.field())

	d.paste("secret")
	assert.Equal(t, "secret", d.password.text())

	editKeys(t, d, keymap.NextFocus)
	assert.Nil(t, d.field(), "Test takes no text")
	d.paste("ignored")

	_, closed := d.key(keymap.Esc, "")
	assert.True(t, closed)

	d.release()
	assert.True(t, d.password.empty())
}

// TestSubsonicEditSave covers Save: an empty name or address is refused without a call, a save
// sends the name, address, user and password and wipes the password, one save runs at a time,
// a refused name says so in the edit dialogs' words, and a save that works closes the dialog.
func TestSubsonicEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := subsonicEdit(t, editor)

	d.name = newTextField(" ")
	d.focus.at = subsonicEditSaveControl
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: "Enter the name", tone: toneFailed}, d.status)

	d.name, d.url = newTextField(" Home "), newTextField("")
	assert.Nil(t, d.save())
	assert.Equal(t, flowStatus{text: "Enter the server URL", tone: toneFailed}, d.status)

	d.url = newTextField("https://music.home.lan")
	d.password.insert(boardPassword)

	editor.EXPECT().EditSubsonic(mock.Anything, boardServerKey, "Home", mock.MatchedBy(func(edit *subsonic.Edit) bool {
		return edit.URL == "https://music.home.lan" && edit.User == "nick" && edit.Password.Reveal() == boardPassword
	})).Return(accounts.Connection{}, accounts.ErrExists).Once()

	save := d.save()
	assert.True(t, d.password.empty(), "the password leaves its field")
	assert.Equal(t, flowStatus{text: savingCopy, tone: toneBusy}, d.status)
	assert.Nil(t, d.save(), "one save at a time")
	assert.False(t, dialogLanded(t, d, save))
	assert.Equal(t, flowStatus{text: nameTakenCopy, tone: toneFailed}, d.status)

	editor.EXPECT().EditSubsonic(mock.Anything, boardServerKey, "Home", mock.Anything).
		Return(accounts.Connection{}, nil).Once()

	d.focus.at = subsonicEditPasswordControl
	cmd, _ = d.press()
	assert.True(t, dialogLanded(t, d, cmd), "a saved edit closes the dialog")
}

// TestSubsonicEditTest covers Test, which logs in as the edit would and says what the server
// reported or why the login failed, and drops an outcome it no longer waits for.
func TestSubsonicEditTest(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := subsonicEdit(t, editor)

	editor.EXPECT().TestSubsonicEdit(mock.Anything, boardServerKey, mock.Anything).
		Return(subsonic.Login{Software: subsonic.Software{Type: "navidrome", Version: "0.58"}, Albums: 1}, nil).Once()

	d.focus.at = subsonicEditTestControl
	cmd, _ := d.press()
	assert.Equal(t, flowStatus{text: connectingCopy, tone: toneBusy}, d.status)
	assert.False(t, dialogLanded(t, d, cmd))
	assert.Equal(t, flowStatus{text: "Connected · Navidrome 0.58 · 1 album", tone: toneDone}, d.status)

	editor.EXPECT().TestSubsonicEdit(mock.Anything, boardServerKey, mock.Anything).
		Return(subsonic.Login{}, subsonic.ErrBadCredentials).Once()

	stale := d.test()
	assert.False(t, dialogLanded(t, d, d.test()))
	assert.Equal(t, flowStatus{text: wrongLoginCopy, tone: toneFailed}, d.status)

	_, _, ok := d.land(sourceEditedMsg{err: errors.New("late"), owner: d, conn: accounts.Connection{}, gen: 0})
	assert.True(t, ok, "an old outcome is the dialog's")
	assert.NotNil(t, stale)

	_, _, ok = d.land(sourceEditedMsg{err: nil, owner: nil, conn: accounts.Connection{}, gen: d.gen})
	assert.False(t, ok, "another dialog's outcome")

	d.focus.at = subsonicEditCancelControl
	_, closed := d.press()
	assert.True(t, closed)
}
