// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// plexClock is a clock the tests move by hand.
type plexClock struct {
	// now is the time the clock reads.
	now time.Time
}

// read returns the clock's time.
func (c *plexClock) read() time.Time {
	return c.now
}

// typeName names a value's type, for messages whose type the package does not export.
func typeName(value any) string {
	return fmt.Sprintf("%T", value)
}

// startedPlex returns the Link Plex dialog over linker with its code showing, the clock its
// countdown counts with, and the commands that wait for approval and tick.
func startedPlex(t *testing.T, linker *fakePlex, relink string) (*plexDialog, *plexClock, []tea.Cmd) {
	t.Helper()

	clock := &plexClock{now: designNow()}
	d := newPlexDialog(t.Context(), linker, testRun(t), clock.read, relink)
	t.Cleanup(d.release)

	cmd, _, ok := d.land(d.start()())
	require.True(t, ok)
	require.Equal(t, plexWaiting, d.phase)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)

	return d, clock, batch
}

// TestPlexChooses covers an account with several servers: they show to choose from, moving the
// focus chooses, and enter adds the server chosen. Cancel closes the dialog.
func TestPlexChooses(t *testing.T) {
	t.Parallel()

	linker := newFakePlex(t)
	linker.choices = []plex.Resource{{Name: "Den"}, {Name: "Attic"}}
	d, _, cmds := startedPlex(t, linker, "")

	add, _, _ := d.land(cmds[0]())
	assert.Nil(t, add)
	require.Equal(t, plexChoosing, d.phase)

	d.key(keymap.Down, "")
	assert.Equal(t, 1, d.choice)

	d.key(keymap.Down, "")
	d.key(keymap.Down, "")
	add, _ = d.key(keymap.Enter, "")
	require.NotNil(t, add, "Add source adds the server chosen")

	d.land(add())
	assert.Contains(t, linker.calls, "add Attic")

	d.phase, d.focus = plexChoosing, focusRing{at: 2, count: 4}
	_, closed := d.key(keymap.Enter, "")
	assert.True(t, closed)

	d.focus.at = 0
	add, _ = d.key(keymap.Enter, "")
	require.NotNil(t, add, "enter on a server adds it")
}

// TestPlexKeys covers Copy link copying the link page, esc and Cancel closing the dialog, a
// paste doing nothing, and a failed start saying why.
func TestPlexKeys(t *testing.T) {
	t.Parallel()

	d, _, _ := startedPlex(t, newFakePlex(t), "")

	cmd, closed := d.key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Contains(t, strings.ToLower(typeName(cmd())), "clipboard")

	d.paste("x")

	_, closed = d.key(keymap.Esc, "")
	assert.True(t, closed)

	d.key(keymap.NextFocus, "")
	_, closed = d.key(keymap.Enter, "")
	assert.True(t, closed)

	_, closed = d.click(plexCodeControls)
	assert.False(t, closed)

	_, closed = d.click(plexCancelControl)
	assert.True(t, closed)

	_, _, ok := d.land(tea.KeyPressMsg{})
	assert.False(t, ok)

	broken := newPlexDialog(t.Context(), newFakePlex(t), testRun(t), designNow, "")
	broken.land(plexStartedMsg{err: errFake, link: nil, owner: broken, gen: 0})
	assert.Equal(t, plexFailed, broken.phase)
}
