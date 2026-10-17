// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestDialogKeys covers the keys that close the dialog, esc and Cancel, the focus moving round
// its controls, and keys on a button typing nothing.
func TestDialogKeys(t *testing.T) {
	t.Parallel()

	d := New(deps(t, designtest.NewSubsonic(), nil))

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, AddControl, d.focus.At)
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, CancelControl, d.focus.At)

	d.Key("x", "x")
	d.Paste("pasted")
	assert.True(t, d.url.Empty())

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
	assert.Same(t, &d.password, d.field())

	d.Paste("secret")
	assert.Equal(t, "secret", d.password.Text())

	designtest.Keys(t, d, keymap.NextFocus)
	assert.Nil(t, d.field(), "Test takes no text")
	d.Paste("ignored")

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
	assert.True(t, d.password.Empty())
}
