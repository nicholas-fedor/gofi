// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// boardFlow stands for the flow the board's dialog waits for: adding a Jellyfin server.
const boardFlow = "jellyfin"

// board returns the No keyring available dialog as its board shows it: for adding a Jellyfin
// server, with the encrypted file chosen.
func board() *Dialog[string] {
	return New(boardFlow, FileControl, WordsFor("linux"))
}

// TestDialogKey covers the focus picking each choice as it lands on it. The focus leaves the
// choice as it is when it passes over the buttons. Enter on a choice or on Continue closes the
// dialog with the choice for the flow.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := board()
	assert.Equal(t, FileControl, d.Choice())

	_, closed := d.Key(keymap.Down, "")
	assert.False(t, closed)
	assert.Equal(t, RetryControl, d.Choice())

	d.Key(keymap.Down, "")
	d.Key(keymap.Down, "")
	assert.Equal(t, doctorControl, d.focus.At)
	assert.Equal(t, SkipControl, d.Choice(), "the buttons pick nothing")

	d.Key(keymap.Down, "")

	cmd, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, PickedMsg[string]{Flow: boardFlow, Choice: SkipControl}, cmd())

	d = board()
	cmd, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	picked, ok := cmd().(PickedMsg[string])
	require.True(t, ok)
	assert.Equal(t, FileControl, picked.Choice)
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
	assert.Equal(t, fmt.Sprintf("%T", tea.SetClipboard(doctorCopy)()), fmt.Sprintf("%T", cmd()))

	assert.Nil(t, d.Paste("text"))
}
