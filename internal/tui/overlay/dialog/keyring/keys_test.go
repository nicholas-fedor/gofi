// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// boardFlow stands for the flow the board's dialog waits for, adding a Jellyfin server.
const boardFlow = "jellyfin"

// board returns the No keyring available dialog as its board shows it, for adding a Jellyfin server
// with the encrypted file chosen.
//
// Returns:
//   - *noKeyring[string]: the dialog.
func board() *noKeyring[string] {
	return newNoKeyring(boardFlow, fileControl, wordsFor("linux"))
}

// TestDialogKey covers the focus picking each choice as it moves onto it. The focus leaves the
// choice as it is when it passes over the buttons. Enter on a choice or on Continue closes the
// dialog with the choice for the flow.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := board()
	assert.Equal(t, fileControl, d.choice)

	_, closed := d.Key(keymap.Down, "")
	assert.False(t, closed)
	assert.Equal(t, retryControl, d.choice)

	d.Key(keymap.Down, "")
	d.Key(keymap.Down, "")
	assert.Equal(t, doctorControl, d.focus.At)
	assert.Equal(t, skipControl, d.choice, "the buttons pick nothing")

	d.Key(keymap.Down, "")

	cmd, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, pickedMsg[string]{Flow: boardFlow, Choice: skipControl}, cmd())

	d = board()
	cmd, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	picked, ok := cmd().(pickedMsg[string])
	require.True(t, ok)
	assert.Equal(t, fileControl, picked.Choice)
}

// TestDialogKeyOthers covers the keys that pick no choice:
//   - esc closes the dialog with nothing picked.
//   - gofi doctor copies its command without closing the dialog.
//   - other keys and a paste do nothing.
func TestDialogKeyOthers(t *testing.T) {
	t.Parallel()

	d := board()

	cmd, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)
	assert.Nil(t, cmd)

	cmd, closed = d.Key("x", "x")
	assert.False(t, closed)
	assert.Nil(t, cmd)

	d.focus.At = doctorControl

	cmd, closed = d.Key(keymap.Enter, "")
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.CopyMsg{Text: doctorCopy}, cmd())

	assert.Nil(t, d.Paste("text"))
}
