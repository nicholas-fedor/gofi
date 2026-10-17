// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// boardPlexKey is the key of the Plex server the Sources board lists.
const boardPlexKey = "plex:4"

// errFake is a failure the tests hand the dialog.
var errFake = errors.New("fake failure")

// testClock is a clock the tests move by hand.
type testClock struct {
	// now is the time the clock reads.
	now time.Time
}

// read returns the clock's time.
func (c *testClock) read() time.Time {
	return c.now
}

// typeName names a value's type, for messages whose type the package does not export.
func typeName(value any) string {
	return fmt.Sprintf("%T", value)
}

// deps returns the dialogs' dependencies over linker and editor, with their calls run at once
// under the test's context and the countdown counted by now.
func deps(t *testing.T, linker Linker, editor Editor, now func() time.Time) Deps {
	t.Helper()

	return Deps{Parent: t.Context(), Linker: linker, Editor: editor, Run: designtest.Run(t), Now: now}
}

// newDialog returns Link Plex over linker, for a new server, or for the source with key relink
// to link again.
func newDialog(t *testing.T, linker Linker, now func() time.Time, relink string) *Dialog {
	t.Helper()

	if relink != "" {
		return NewSignIn(deps(t, linker, nil, now), &signin.Source{Key: relink, Name: "Plex", URL: "", User: ""})
	}

	return New(deps(t, linker, nil, now))
}

// startedPlex returns the Link Plex dialog over linker with its code showing, the clock its
// countdown counts with, and the commands that wait for approval and tick.
func startedPlex(t *testing.T, linker *designtest.Plex, relink string) (*Dialog, *testClock, []tea.Cmd) {
	t.Helper()

	clock := &testClock{now: designtest.Now()}
	d := newDialog(t, linker, clock.read, relink)
	t.Cleanup(d.Release)

	cmd, _, ok := d.Land(d.Open()())
	require.True(t, ok)
	require.Equal(t, phaseWaiting, d.phase)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)

	return d, clock, batch
}

// TestPlexChooses covers an account with several servers: they show to choose from, moving the
// focus chooses, and enter adds the server chosen. Cancel closes the dialog.
func TestPlexChooses(t *testing.T) {
	t.Parallel()

	linker := designtest.NewPlex(t)
	linker.Choices = []plex.Resource{{Name: "Den"}, {Name: "Attic"}}
	d, _, cmds := startedPlex(t, linker, "")

	add, _, _ := d.Land(cmds[0]())
	assert.Nil(t, add)
	require.Equal(t, phaseChoosing, d.phase)

	d.Key(keymap.Down, "")
	assert.Equal(t, 1, d.choice)

	d.Key(keymap.Down, "")
	d.Key(keymap.Down, "")
	add, _ = d.Key(keymap.Enter, "")
	require.NotNil(t, add, "Add source adds the server chosen")

	d.Land(add())
	assert.Contains(t, linker.Calls, "add Attic")

	d.phase, d.focus = phaseChoosing, form.Focus{At: 2, Count: 4}
	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed)

	d.focus.At = 0
	add, _ = d.Key(keymap.Enter, "")
	require.NotNil(t, add, "enter on a server adds it")
}
