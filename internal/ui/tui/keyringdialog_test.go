// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// keyringBoard returns the No keyring available dialog as its board shows it: for adding a
// Jellyfin server, with the encrypted file chosen.
func keyringBoard() *keyringDialog {
	return newKeyringDialog(serverFlow{key: "", kind: flowJellyfin}, keyringFileControl, keyringWordsFor("linux"))
}

// TestKeyringChoose covers the focus picking each choice as it lands on it and leaving the
// choice as it passes over the buttons, and enter on a choice or on Continue closing the dialog
// with the choice for the flow.
func TestKeyringChoose(t *testing.T) {
	t.Parallel()

	d := keyringBoard()
	assert.Equal(t, keyringFileControl, d.choice)

	_, closed := d.key(keymap.Down, "")
	assert.False(t, closed)
	assert.Equal(t, keyringRetryControl, d.choice)

	d.key(keymap.Down, "")
	d.key(keymap.Down, "")
	assert.Equal(t, keyringDoctorControl, d.focus.at)
	assert.Equal(t, keyringSkipControl, d.choice, "the buttons pick nothing")

	d.key(keymap.Down, "")

	cmd, closed := d.key(keymap.Enter, "")
	assert.True(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, keyringPickedMsg{flow: serverFlow{key: "", kind: flowJellyfin}, choice: keyringSkipControl}, cmd())

	d = keyringBoard()
	cmd, closed = d.key(keymap.Enter, "")
	assert.True(t, closed)

	picked, ok := cmd().(keyringPickedMsg)
	require.True(t, ok)
	assert.Equal(t, keyringFileControl, picked.choice)
}

// TestKeyringKeys covers esc closing the dialog with nothing picked, gofi doctor copying its
// command without closing the dialog, other keys doing nothing, and the dialog taking no
// message, paste or release.
func TestKeyringKeys(t *testing.T) {
	t.Parallel()

	d := keyringBoard()

	cmd, closed := d.key(keymap.Esc, "")
	assert.True(t, closed)
	assert.Nil(t, cmd)

	cmd, closed = d.key("x", "x")
	assert.False(t, closed)
	assert.Nil(t, cmd)

	d.focus.at = keyringDoctorControl

	cmd, closed = d.key(keymap.Enter, "")
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, typeName(tea.SetClipboard(doctorCopy)()), typeName(cmd()))

	d.paste("text")
	d.release()

	_, closed, ok := d.land(keyringPickedMsg{flow: d.flow, choice: keyringFileControl})
	assert.False(t, closed)
	assert.False(t, ok)

	assert.Equal(t, keyringSkipControl, newKeyringDialog(d.flow, 9, d.words).choice, "a choice past the last is the last")
}
