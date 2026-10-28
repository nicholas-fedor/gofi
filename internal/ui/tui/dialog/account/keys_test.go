// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestDialogKeys covers the keys that close the dialog, esc and Cancel, the focus moving round
// its controls, and keys on a button typing nothing.
func TestDialogKeys(t *testing.T) {
	t.Parallel()

	d := New(deps(t, designtest.NewAccounts(t)), Subsonic())

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, d.Control(ActionControl), d.focus.At)
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, d.Control(CancelControl), d.focus.At)

	d.Key("x", "x")
	d.Paste("pasted")
	assert.True(t, d.inputs[urlField].Empty())

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)
}

// TestEditKeys covers the keys: enter moves on from the name, the address and the user, typing
// edits the field in focus and clears the status line, a paste goes into it, the focus keys
// move it, and esc closes the dialog.
func TestEditKeys(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)
	d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

	designtest.Keys(t, d, keymap.Backspace, "x")
	assert.Equal(t, "Navidromx", d.name.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone)

	designtest.Keys(t, d, keymap.Enter, keymap.Enter, keymap.Enter)
	assert.Same(t, &d.inputs[passwordField], d.field())

	d.Paste("secret")
	assert.Equal(t, "secret", d.inputs[passwordField].Text())

	designtest.Keys(t, d, keymap.NextFocus)
	assert.Nil(t, d.field(), "Test takes no text")
	d.Paste("ignored")

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
	assert.True(t, d.inputs[passwordField].Empty())
}

// TestDialogClick covers clicks on Add Navidrome / Subsonic: a click on a field focuses it, a
// click on Test tests the login, a place past the controls clicks nothing, and Cancel closes the
// dialog.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := filledDialog(t, designtest.NewAccounts(t))

	cmd, closed := d.Click(d.Control(signin.FieldUser))
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, d.Control(signin.FieldUser), d.Focus())

	cmd, _ = d.Click(d.Control(TestControl))
	require.NotNil(t, cmd)

	cmd, closed = d.Click(d.controls())
	assert.Nil(t, cmd)
	assert.False(t, closed, "a place past the controls clicks nothing")
	assert.Equal(t, d.Control(TestControl), d.Focus())

	_, closed = d.Click(d.Control(CancelControl))
	assert.True(t, closed)
}

// TestEditClick covers clicks on the Edit dialog: a click on a field focuses it, a click on
// Cancel closes the dialog, and a click outside the controls changes nothing.
func TestEditClick(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)

	cmd, closed := d.Click(d.Control(signin.FieldUser))
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Same(t, &d.inputs[userField], d.field())

	_, closed = d.Click(d.controls())
	assert.False(t, closed)
	assert.Same(t, &d.inputs[userField], d.field())

	_, closed = d.Click(d.Control(CancelControl))
	assert.True(t, closed)
}

// TestRelink covers the edit of a kind that relinks: titled Edit and the source's name, its Name
// field alone in focus, Link again at the left, which closes the dialog and asks for the dialog
// that signs in to the source again, and no code to start.
func TestRelink(t *testing.T) {
	t.Parallel()

	d := NewEdit(deps(t, designtest.NewAccounts(t)), Plex(), boardPlex())
	assert.Equal(t, "Edit Plex", d.title)
	assert.Equal(t, d.Control(NameControl), d.focus.At)
	assert.Equal(t, 1, d.Control(RelinkControl), "Link again follows the name")

	frame := drawn(t, d).Plain()
	for _, want := range []string{"╭─ Edit Plex ─", form.NameCopy, linkAgainCopy, "Cancel    Save"} {
		assert.Contains(t, frame, want)
	}

	assert.NotContains(t, frame, "plex.tv/link")

	designtest.Keys(t, d, "-", "2")
	assert.Equal(t, "Plex-2", d.name.Text())

	cmd, closed := d.Click(d.Control(RelinkControl))
	require.NotNil(t, cmd)
	assert.True(t, closed)
	assert.Equal(t, signindialog.AgainMsg{Key: designtest.PlexKey}, cmd())
}
