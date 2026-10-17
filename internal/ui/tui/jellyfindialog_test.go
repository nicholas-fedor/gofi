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
	t.Cleanup(d.release)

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
	assert.Equal(t, boardJellyfinURL, d.url.text())

	start, _ := d.key(keymap.Enter, "")
	wait, _, _ := d.land(start())

	msg := wait()
	added, ok := msg.(serverAddedMsg)
	require.True(t, ok)
	assert.True(t, added.relinked)

	d.focus.at = jellyfinUsePasswordControl
	d.key(keymap.Enter, "")
	d.focus.at = jellyfinPasswordControl
	d.paste("pw")

	cmd, _ := d.key(keymap.Enter, "")
	d.land(cmd())

	assert.Equal(t, []string{"start", "relink " + boardJellyfinKey, "relink-password " + boardJellyfinKey + " nick pw"},
		adder.calls)
}

// TestJellyfinKeys covers the keys that close the dialog, esc and Cancel, a click on the address
// focusing it, and messages that are not the dialog's.
func TestJellyfinKeys(t *testing.T) {
	t.Parallel()

	d := newTestJellyfinDialog(t, newFakeJellyfin(t), nil)

	_, closed := d.key(keymap.Esc, "")
	assert.True(t, closed)

	d.key(keymap.PrevFocus, "")
	assert.Equal(t, jellyfinQuickCancelControl, d.focus.at)

	_, closed = d.key(keymap.Enter, "")
	assert.True(t, closed)

	cmd, closed := d.click(jellyfinURLControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, jellyfinURLControl, d.focus.at, "a click on the address only focuses it")

	cmd, closed = d.click(jellyfinPasswordControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, _, ok := d.land(tea.KeyPressMsg{})
	assert.False(t, ok)

	_, closed = d.click(jellyfinQuickCancelControl)
	assert.True(t, closed)
}
