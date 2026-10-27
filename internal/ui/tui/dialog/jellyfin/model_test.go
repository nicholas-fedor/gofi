// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// boardJellyfinKey is the key of the Jellyfin server the Sources board lists.
const boardJellyfinKey = "jellyfin:2"

// deps returns the dialogs' dependencies over accts, with their calls run at once
// under the test's context.
func deps(t *testing.T, accts Accounts) Deps {
	t.Helper()

	return Deps{Parent: t.Context(), Accounts: accts, Run: designtest.Run(t)}
}

// newTestDialog returns Add Jellyfin over adder, for a new server, or for the server src to sign
// in to again, with the board's address and user.
func newTestDialog(t *testing.T, adder Accounts, src *signindialog.Source) *Dialog {
	t.Helper()

	d := New(deps(t, adder))
	if src != nil {
		d = NewSignIn(deps(t, adder), src)
	}

	t.Cleanup(d.Release)

	return d
}

// TestJellyfinSignIn covers signing in to a server again: the title names it, its address is
// filled in, and Quick Connect and the password both store a new token for it.
func TestJellyfinSignIn(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	src := &signindialog.Source{Key: boardJellyfinKey, Name: "Jellyfin", URL: designtest.BoardJellyfinURL, User: "nick"}
	d := newTestDialog(t, adder, src)

	assert.Equal(t, "Sign in to Jellyfin", d.title)
	assert.Equal(t, designtest.BoardJellyfinURL, d.url.Text())

	start, _ := d.Key(keymap.Enter, "")
	wait, _, _ := d.Land(start())

	msg := wait()
	added, ok := msg.(signindialog.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, added.Relinked)

	d.focus.At = usePasswordControl
	d.Key(keymap.Enter, "")
	d.focus.At = passwordControl
	d.Paste("pw")

	cmd, _ := d.Key(keymap.Enter, "")
	d.Land(cmd())

	assert.Equal(t, []string{
		"start-again " + boardJellyfinKey, "relink " + boardJellyfinKey,
		"password-again " + boardJellyfinKey + " nick pw", "relink " + boardJellyfinKey,
	}, adder.Calls)
}

// TestJellyfinLand covers a message that is no outcome of the dialog's left alone.
func TestJellyfinLand(t *testing.T) {
	t.Parallel()

	d := newTestDialog(t, designtest.NewJellyfin(t), nil)

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
