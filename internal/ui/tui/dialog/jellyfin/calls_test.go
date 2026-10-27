// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestJellyfinQuickConnect covers the Quick Connect mode: enter in the address starts a sign-in,
// whose code then shows waiting for approval, and the approval adds the server and closes the
// dialog.
func TestJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	d := newTestDialog(t, adder, nil)

	d.Paste(designtest.BoardJellyfinURL)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight is not started twice")

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, d.flow)
	assert.Equal(t, designtest.BoardQuickCode, d.code)
	assert.Equal(t, form.Status{Text: waitingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok = d.Land(wait())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "add"}, adder.Calls)
}

// TestJellyfinStopsWaiting covers the wait for approval stopping when the address changes, whose
// outcome then is dropped, and a failed wait saying why.
func TestJellyfinStopsWaiting(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	adder.Hold = true

	d := newTestDialog(t, adder, nil)
	d.url = form.NewInput(designtest.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	wait, _, _ := d.Land(start())

	d.Key("x", "x")
	assert.Nil(t, d.flow, "a changed address drops the code")

	_, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.ToneNone, d.status.Tone, "the stopped wait's outcome is dropped")

	adder.Hold = false
	adder.Err = fmt.Errorf("start quick connect: %w", jellyfin.ErrQuickConnectOff)

	start, _ = d.Key(keymap.Enter, "")
	wait, _, _ = d.Land(start())
	d.Land(wait())
	assert.Equal(t, form.Status{Text: "Quick Connect is off on this server", Tone: form.ToneFailed}, d.status)
	assert.Nil(t, d.flow)

	_, _, ok = d.Land(startedMsg{err: nil, flow: nil, code: "", owner: nil, gen: 0})
	assert.False(t, ok, "another dialog's outcome is not this one's")
}

// TestJellyfinPassword covers the password mode: Use password asks for a user and password, the
// Password field's enter logs in with them and wipes the field, Quick Connect goes back, and a
// field left empty is named.
func TestJellyfinPassword(t *testing.T) {
	t.Parallel()

	adder := designtest.NewJellyfin(t)
	d := newTestDialog(t, adder, nil)

	start, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, start)
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput(designtest.BoardJellyfinURL)
	d.focus.At = usePasswordControl
	d.Key(keymap.Enter, "")
	require.True(t, d.withPassword)
	assert.Equal(t, userControl, d.focus.At)

	d.focus.At = addControl
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the username", Tone: form.ToneFailed}, d.status)

	d.focus.At = userControl
	d.Paste("nick")
	d.Key(keymap.Enter, "")
	d.Paste(designtest.BoardPassword)

	cmd, _ = d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.True(t, d.password.Empty(), "the login takes the password out of its field")

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a login in flight is not started twice")

	_, closed, _ := d.Land(cmd())
	assert.True(t, closed)
	assert.Equal(t, []string{"password nick " + designtest.BoardPassword, "add"}, adder.Calls)

	d.focus.At = quickConnectControl
	d.Key(keymap.Enter, "")
	assert.False(t, d.withPassword)
	assert.Equal(t, urlControl, d.focus.At)
}
