// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errRefused is a server's refusal.
var errRefused = errors.New("refused")

// boardJellyfin returns the Jellyfin server the boards list, with its address and user.
func boardJellyfin() *signindialog.Source {
	return &signindialog.Source{
		Key: designtest.JellyfinKey, Name: "Jellyfin", URL: designtest.BoardJellyfinURL, User: "nick",
	}
}

// land hands the dialog the message a command delivers, failing the test when it is not the
// dialog's. It returns the command and whether the dialog closed.
func land(t *testing.T, d *Dialog, cmd tea.Cmd) (tea.Cmd, bool) {
	t.Helper()

	require.NotNil(t, cmd)

	next, closed, ok := d.Land(cmd())
	require.True(t, ok)

	return next, closed
}

// TestQuickConnect covers adding a Jellyfin server with Quick Connect. The address's enter starts
// the sign-in, whose code shows while it waits. The approval adds the server and closes the
// dialog. A refused add says why.
func TestQuickConnect(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	d := New(deps(t, jellyfinOver(t, adder)), Jellyfin())

	start, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, start, "no address, no start")
	assert.Equal(t, status.MissingCopy+"server URL", d.Status().Text)

	d.Paste(designtest.BoardJellyfinURL)

	start, _ = d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	assert.Equal(t, designtest.BoardQuickCode, d.code)
	assert.Equal(t, jellyfinWaitingCopy, d.Status().Text)
	assert.Contains(t, drawn(t, d).Plain(), jellyfinWaitingCopy)
	assert.Equal(t, -1, d.Control(ActionControl), "an add that waits on a code has no action button")

	_, closed := land(t, d, wait)
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "add"}, adder.Calls)

	refused := designtest.NewJellyfin(t)
	refused.Err = errRefused
	d = New(deps(t, jellyfinOver(t, refused)), Jellyfin())
	d.Paste(designtest.BoardJellyfinURL)

	start, _ = d.Key(keymap.Enter, "")
	wait, _ = land(t, d, start)
	_, closed = land(t, d, wait)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.Status().Tone)
	assert.Empty(t, d.code, "a failure stops the wait")
}

// TestQuickConnectStops covers the wait for approval stopping: a changed address drops the code
// and the outcome of its wait, and closing the dialog stops it.
func TestQuickConnectStops(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	adder.Hold = true
	d := New(deps(t, jellyfinOver(t, adder)), Jellyfin())
	d.Paste(designtest.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	require.NotEmpty(t, d.code)

	d.Key("x", "x")
	assert.Empty(t, d.code, "the address changed")

	_, _, ok := d.Land(wait())
	assert.True(t, ok)
	assert.Empty(t, d.Status().Text, "the stopped wait changes nothing")

	start, _ = d.Key(keymap.Enter, "")
	_, _ = land(t, d, start)
	require.NotEmpty(t, d.code)

	d.Release()
	assert.Empty(t, d.code)
}

// TestSwitchMethod covers Use password and Quick Connect. The password method shows the user and
// the password with the focus on the user, and adds with them. Switching back wipes the password.
func TestSwitchMethod(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	d := New(deps(t, jellyfinOver(t, adder)), Jellyfin())
	d.Paste(designtest.BoardJellyfinURL)

	d.Click(d.Control(SwitchControl))
	assert.Equal(t, d.Control(signin.FieldUser), d.Focus())
	assert.Equal(t, -1, d.Control(TestControl), "the switch stands where Test does")

	d.Paste("nick")
	d.Key(keymap.Enter, "")
	d.Paste("secret")

	add, _ := d.Key(keymap.Enter, "")
	_, closed := land(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, []string{"password nick secret", "add"}, adder.Calls)

	d = New(deps(t, jellyfinOver(t, adder)), Jellyfin())
	d.Click(d.Control(SwitchControl))
	d.Click(d.Control(signin.FieldPassword))
	d.Paste("secret")
	d.Click(d.Control(SwitchControl))
	assert.Equal(t, d.Control(signin.FieldURL), d.Focus())
	assert.True(t, d.input(signin.FieldPassword).Empty(), "Quick Connect asks no password")
}

// TestJellyfinEdit covers editing a Jellyfin server. Save keeps the token and refuses a new user
// without a new sign-in. A password signs in again as its user. Quick Connect signs in again
// before the edit.
func TestJellyfinEdit(t *testing.T) {
	t.Parallel()

	editor := designtest.NewJellyfin(t)
	d := NewEdit(deps(t, jellyfinOver(t, editor)), Jellyfin(), boardJellyfin())

	save, closed := d.Click(d.Control(ActionControl))
	assert.False(t, closed)

	_, closed = land(t, d, save)
	assert.True(t, closed)
	assert.Equal(t, []string{"edit " + designtest.JellyfinKey + " Jellyfin"}, editor.Calls)

	d = NewEdit(deps(t, jellyfinOver(t, editor)), Jellyfin(), boardJellyfin())
	d.Click(d.Control(SwitchControl))
	d.Click(d.Control(signin.FieldUser))
	d.Key("x", "x")

	refused, _ := d.Click(d.Control(ActionControl))
	assert.Nil(t, refused)
	assert.Equal(t, status.NewUserSignsInCopy, d.Status().Text)

	d.Click(d.Control(signin.FieldPassword))
	d.Paste("secret")

	edit, _ := d.Click(d.Control(ActionControl))
	assert.Equal(t, status.ConnectingCopy, d.Status().Text)

	_, closed = land(t, d, edit)
	assert.True(t, closed)
	assert.Contains(t, editor.Calls, "edit-password "+designtest.JellyfinKey+" nickx secret")

	d = NewEdit(deps(t, jellyfinOver(t, editor)), Jellyfin(), boardJellyfin())
	d.Click(d.Control(signin.FieldURL))

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	_, closed = land(t, d, wait)
	assert.True(t, closed)
	assert.Contains(t, editor.Calls, "start-again "+designtest.JellyfinKey)
	assert.Contains(t, editor.Calls, "edit-quick "+designtest.JellyfinKey)
}

// TestJellyfinSignIn covers signing in to a Jellyfin server again: the dialog opens on Quick
// Connect with the address filled in, and the approval signs in to the server it names.
func TestJellyfinSignIn(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	d := NewSignIn(deps(t, jellyfinOver(t, adder)), Jellyfin(), boardJellyfin())
	assert.Equal(t, d.Control(signin.FieldURL), d.Focus())

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	_, closed := land(t, d, wait)
	assert.True(t, closed)
	assert.Equal(t, []string{"start-again " + designtest.JellyfinKey, "relink " + designtest.JellyfinKey}, adder.Calls)
}
