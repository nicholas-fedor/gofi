// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestPlexKeys covers Copy link copying the link page, esc and Cancel closing the dialog, a
// paste doing nothing, and a failed start saying why.
func TestPlexKeys(t *testing.T) {
	t.Parallel()

	d, _, _ := startedPlex(t, designtest.NewPlex(t), "")

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Contains(t, strings.ToLower(typeName(cmd())), "clipboard")

	d.Paste("x")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.NextFocus, "")
	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	_, closed = d.Click(codeControls)
	assert.False(t, closed)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	broken := newDialog(t, designtest.NewPlex(t), designtest.Now, "")
	broken.Land(startedMsg{err: errFake, flow: nil, prompt: signin.Prompt{}, owner: broken, gen: 0})
	assert.Equal(t, phaseFailed, broken.phase)
}

// TestPlexEditKeys covers the dialog as it opens, titled Edit and the server's name with the
// name in focus, the keys that edit the name and clear the status line, a paste into it, and
// esc, which closes the dialog.
func TestPlexEditKeys(t *testing.T) {
	t.Parallel()

	d := plexEdit(t, nil)
	assert.Equal(t, "Edit Plex", d.title)
	assert.Equal(t, editNameControl, d.focus.At)
	assert.Equal(t, form.Gaps(editFields), d.Gaps())

	d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}
	designtest.Keys(t, d, "-", "2")
	assert.Equal(t, "Plex-2", d.name.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone)

	d.Paste("x")
	assert.Equal(t, "Plex-2x", d.name.Text())

	designtest.Keys(t, d, keymap.NextFocus, "y")
	assert.Equal(t, "Plex-2x", d.name.Text(), "a button takes no text")
	d.Paste("z")
	assert.Equal(t, "Plex-2x", d.name.Text())

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
}
