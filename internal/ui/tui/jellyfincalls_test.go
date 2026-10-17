// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestJellyfinQuickConnect covers the Quick Connect mode: enter in the address starts a sign-in,
// whose code then shows waiting for approval, and the approval adds the server and closes the
// dialog.
func TestJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	adder := newFakeJellyfin(t)
	d := newTestJellyfinDialog(t, adder, nil)

	d.paste(boardJellyfinURL)

	start, closed := d.key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, flowStatus{text: connectingCopy, tone: toneBusy}, d.status)

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight is not started twice")

	wait, _, ok := d.land(start())
	require.True(t, ok)
	require.NotNil(t, d.qc)
	assert.Equal(t, boardQuickCode, d.qc.Code())
	assert.Equal(t, flowStatus{text: jellyfinWaitingCopy, tone: toneBusy}, d.status)

	_, closed, ok = d.land(wait())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "add"}, adder.calls)
}

// TestJellyfinStopsWaiting covers the wait for approval stopping when the address changes, whose
// outcome then is dropped, and a failed wait saying why.
func TestJellyfinStopsWaiting(t *testing.T) {
	t.Parallel()

	adder := newFakeJellyfin(t)
	adder.hold = true

	d := newTestJellyfinDialog(t, adder, nil)
	d.url = newTextField(boardJellyfinURL)

	start, _ := d.key(keymap.Enter, "")
	wait, _, _ := d.land(start())

	d.key("x", "x")
	assert.Nil(t, d.qc, "a changed address drops the code")

	_, closed, ok := d.land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, toneNone, d.status.tone, "the stopped wait's outcome is dropped")

	adder.hold = false
	adder.err = fmt.Errorf("start quick connect: %w", jellyfin.ErrQuickConnectOff)

	start, _ = d.key(keymap.Enter, "")
	wait, _, _ = d.land(start())
	d.land(wait())
	assert.Equal(t, flowStatus{text: quickConnectOffCopy, tone: toneFailed}, d.status)
	assert.Nil(t, d.qc)

	_, _, ok = d.land(jellyfinStartedMsg{err: nil, qc: nil, owner: nil, gen: 0})
	assert.False(t, ok, "another dialog's outcome is not this one's")
}

// TestJellyfinPassword covers the password mode: Use password asks for a user and password, the
// Password field's enter logs in with them and wipes the field, Quick Connect goes back, and a
// field left empty is named.
func TestJellyfinPassword(t *testing.T) {
	t.Parallel()

	adder := newFakeJellyfin(t)
	d := newTestJellyfinDialog(t, adder, nil)

	start, _ := d.key(keymap.Enter, "")
	assert.Nil(t, start)
	assert.Equal(t, flowStatus{text: "Enter the server URL", tone: toneFailed}, d.status)

	d.url = newTextField(boardJellyfinURL)
	d.focus.at = jellyfinUsePasswordControl
	d.key(keymap.Enter, "")
	require.True(t, d.withPassword)
	assert.Equal(t, jellyfinUserControl, d.focus.at)

	d.focus.at = jellyfinAddControl
	cmd, _ := d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the username", tone: toneFailed}, d.status)

	d.focus.at = jellyfinUserControl
	d.paste("nick")
	d.key(keymap.Enter, "")
	d.paste(boardPassword)

	cmd, _ = d.key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.True(t, d.password.empty(), "the login takes the password out of its field")

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "a login in flight is not started twice")

	_, closed, _ := d.land(cmd())
	assert.True(t, closed)
	assert.Equal(t, []string{"password nick " + boardPassword}, adder.calls)

	d.focus.at = jellyfinQuickConnectControl
	d.key(keymap.Enter, "")
	assert.False(t, d.withPassword)
	assert.Equal(t, jellyfinURLControl, d.focus.at)
}
