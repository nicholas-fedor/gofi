// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestRemoveKey covers the remove dialog's keys:
//   - y and enter remove the station and close the dialog.
//   - n and esc close it.
//   - every other key waits.
func TestRemoveKey(t *testing.T) {
	t.Parallel()

	station := ntsRadio()

	for _, key := range []string{keymap.Confirm, keymap.Enter} {
		editor := designtest.NewStations()
		d := NewRemove(deps(t, editor), &station)

		cmd, closed := d.Key(key, "")
		require.True(t, closed, key)
		assert.Equal(t, RemovedMsg{Err: nil, Name: "NTS Radio 1"}, cmd(), key)
		assert.Equal(t, []string{"NTS Radio 1"}, editor.Removed, key)
	}

	editor := designtest.NewStations()
	d := NewRemove(deps(t, editor), &station)

	for _, key := range []string{keymap.Cancel, keymap.Esc} {
		cmd, closed := d.Key(key, "")
		assert.True(t, closed, key)
		assert.Nil(t, cmd, key)
	}

	cmd, closed := d.Key("x", "x")
	assert.False(t, closed)
	assert.Nil(t, cmd)
	assert.Empty(t, editor.Removed)

	_, _, ok := d.Land(RemovedMsg{Err: nil, Name: "NTS Radio 1"})
	assert.False(t, ok, "the dialog waits for no outcome")
	assert.Nil(t, d.Paste("x"))
	d.Release()
}
