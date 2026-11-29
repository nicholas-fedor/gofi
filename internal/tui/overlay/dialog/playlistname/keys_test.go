// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// testDialog returns a New playlist dialog whose save answers with err and records the name it
// saved, and whose done records the name that went through.
func testDialog(t *testing.T, err error) (*Dialog, *[]string) {
	t.Helper()

	var saved []string

	return newCreate(Deps{
		Save: func(_ context.Context, name string) error {
			saved = append(saved, name)

			return err
		},
		Done: func(name string) tea.Cmd {
			saved = append(saved, "done "+name)

			return nil
		},
		Run: designtest.Run(t),
	}), &saved
}

// TestDialogKey covers the name dialog's keys:
//   - typing and pasting go into the name.
//   - tab and the arrows move the focus.
//   - enter saves the name, which closes the dialog.
//   - esc closes the dialog.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d, saved := testDialog(t, nil)

	for _, char := range "Trip" {
		_, closed := d.Key(string(char), string(char))
		assert.False(t, closed)
	}

	assert.Nil(t, d.Paste(" Hop"))
	assert.Equal(t, "Trip Hop", d.entry.Input.Text())

	_, closed := d.Key(keymap.NextFocus, "")
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, box.CancelCopy), d.entry.Focus.At)

	_, closed = d.Key(keymap.NextFocus, "")
	assert.False(t, closed)

	assert.Nil(t, d.Paste("ignored"), "a paste with the field out of focus types nothing")
	assert.Equal(t, "Trip Hop", d.entry.Input.Text())

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, creatingCopy, d.entry.Status.Text)

	cmd, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Nil(t, cmd)
	assert.Equal(t, []string{"Trip Hop", "done Trip Hop"}, *saved)

	d.Key("x", "x")
	assert.Equal(t, "Trip Hop", d.entry.Input.Text(), "keys on a button type nothing")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
}
