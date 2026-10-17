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

// newTestJellyfinDialog returns the Add Jellyfin dialog over adder, for a new server, or for
// the server src to sign in to again.
func newTestJellyfinDialog(t *testing.T, adder *fakeJellyfin, src *Source) *jellyfinDialog {
	t.Helper()

	d := newJellyfinDialog(&jellyfinDeps{
		parent: t.Context(), adder: adder, run: testRun(t), src: src,
		details: serverDetails{url: boardJellyfinURL, user: "nick"},
	})
	t.Cleanup(d.Release)

	return d
}

// TestJellyfinSignIn covers signing in to a server again: the title names it, its address is
// filled in, and Quick Connect and the password both store a new token for it.
func TestJellyfinSignIn(t *testing.T) {
	t.Parallel()

	adder := newFakeJellyfin(t)
	src := &Source{Key: boardJellyfinKey, Name: "Jellyfin"}
	d := newTestJellyfinDialog(t, adder, src)

	assert.Equal(t, "Sign in to Jellyfin", d.title)
	assert.Equal(t, boardJellyfinURL, d.url.Text())

	start, _ := d.Key(keymap.Enter, "")
	wait, _, _ := d.Land(start())

	msg := wait()
	added, ok := msg.(serverAddedMsg)
	require.True(t, ok)
	assert.True(t, added.relinked)

	d.focus.At = jellyfinUsePasswordControl
	d.Key(keymap.Enter, "")
	d.focus.At = jellyfinPasswordControl
	d.Paste("pw")

	cmd, _ := d.Key(keymap.Enter, "")
	d.Land(cmd())

	assert.Equal(t, []string{"start", "relink " + boardJellyfinKey, "relink-password " + boardJellyfinKey + " nick pw"},
		adder.calls)
}

// TestJellyfinKeys covers the keys that close the dialog, esc and Cancel, a click on the address
// focusing it, and messages that are not the dialog's.
func TestJellyfinKeys(t *testing.T) {
	t.Parallel()

	d := newTestJellyfinDialog(t, newFakeJellyfin(t), nil)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, jellyfinQuickCancelControl, d.focus.At)

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	cmd, closed := d.Click(jellyfinURLControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, jellyfinURLControl, d.focus.At, "a click on the address only focuses it")

	cmd, closed = d.Click(jellyfinPasswordControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	_, closed = d.Click(jellyfinQuickCancelControl)
	assert.True(t, closed)
}
