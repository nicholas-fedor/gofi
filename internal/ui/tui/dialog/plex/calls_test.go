// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestPlexLinks covers linking an account with one server: the code with its countdown, the
// countdown moving on, and the approval adding the server and closing the dialog.
func TestPlexLinks(t *testing.T) {
	t.Parallel()

	linker := designtest.NewPlex(t)
	d, clock, cmds := startedPlex(t, linker, "")

	assert.Equal(t, plextest.LinkCode, d.code)
	assert.Equal(t, "Waiting for approval · expires in 15:00", d.waitingStatus().Text)

	clock.now = clock.now.Add(28 * time.Second)

	next, _, ok := d.Land(tickMsg{owner: d, gen: d.gen})
	require.True(t, ok)
	assert.NotNil(t, next)
	assert.Equal(t, "Waiting for approval · expires in 14:32", d.waitingStatus().Text)

	add, _, ok := d.Land(cmds[0]())
	require.True(t, ok)
	require.NotNil(t, add)
	assert.Equal(t, phaseAdding, d.phase)

	_, closed, _ := d.Land(add())
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "wait", "add " + plextest.ServerName}, linker.Calls)
}

// TestPlexStops covers the ways the sign-in stops: the code expiring by the countdown, an
// account with no server, and a failed wait, each saying why, and a wait the dialog stopped
// itself saying nothing.
func TestPlexStops(t *testing.T) {
	t.Parallel()

	d, clock, _ := startedPlex(t, designtest.NewPlex(t), "")

	clock.now = d.expires
	next, _, _ := d.Land(tickMsg{owner: d, gen: d.gen})
	assert.Nil(t, next)
	assert.Equal(t, phaseFailed, d.phase)
	assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.status)

	_, _, ok := d.Land(tickMsg{owner: d, gen: d.gen})
	assert.True(t, ok, "a tick after the code expired changes nothing")

	empty := designtest.NewPlex(t)
	empty.Choices = nil
	none, _, cmds := startedPlex(t, empty, "")
	none.Land(cmds[0]())
	assert.Equal(t, form.Status{Text: noServerCopy, Tone: form.ToneFailed}, none.status)

	failing := designtest.NewPlex(t)
	failing.Err = plex.ErrLinkExpired
	failed, _, cmds := startedPlex(t, failing, "")
	failed.Land(cmds[0]())
	assert.Equal(t, phaseFailed, failed.phase)

	held := designtest.NewPlex(t)
	held.Hold = true
	stopped, _, cmds := startedPlex(t, held, "")
	stopped.Release()

	stopped.Land(cmds[0]())
	assert.Equal(t, phaseWaiting, stopped.phase, "the dialog's own stop says nothing")

	_, _, ok = stopped.Land(approvedMsg{err: nil, owner: nil, choose: signin.Choose{Pick: nil, Options: nil}, gen: 0})
	assert.False(t, ok, "another dialog's outcome is not this one's")
}

// TestPlexRelinks covers linking a Plex source again, which stores the account's new tokens
// for it once the user approves the code.
func TestPlexRelinks(t *testing.T) {
	t.Parallel()

	linker := designtest.NewPlex(t)
	d, _, cmds := startedPlex(t, linker, boardPlexKey)

	add, _, _ := d.Land(cmds[0]())
	require.NotNil(t, add)

	msg, ok := add().(signindialog.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, msg.Relinked)
	assert.Equal(t, []string{"start", "wait", "relink " + boardPlexKey}, linker.Calls)
}
