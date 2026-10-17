// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// welcomeRig is a Welcome dialog wired to fakes.
type welcomeRig struct {
	// state is the dialog.
	state *welcomeState
	// setup records the counts, folders and scans.
	setup *fakeSetup
	// store records the theme writes.
	store *fakeSettingSetter
	// applied records each pick the dialog painted with, as name/mode.
	applied []string
}

// newWelcomeRig returns the Welcome dialog over ~/Music with gofi's theme following a dark
// terminal, whose calls run at once under the test's context.
func newWelcomeRig(t *testing.T) *welcomeRig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	rig := &welcomeRig{state: nil, setup: newFakeSetup(), store: &fakeSettingSetter{err: nil, writes: nil}, applied: nil}
	rig.state = newWelcome(&welcomeDeps{
		parent: t.Context(), setup: rig.setup, store: rig.store,
		apply: func(name, mode string) { rig.applied = append(rig.applied, name+"/"+mode) },
		run:   testRun(t), folder: "~/Music", kept: themePick{name: fallbackTheme, mode: appearanceAuto},
		themes: themes, detected: theme.Dark,
	})

	return rig
}

// focusOn moves the focus to the first control of a kind.
func (r *welcomeRig) focusOn(t *testing.T, control welcomeControl) {
	t.Helper()

	for i, each := range r.state.controls() {
		if each == control {
			r.state.focus.At = i

			return
		}
	}

	require.Failf(t, "no such control", "%d", control)
}

// TestWelcomeControls covers the focus order, from the folder to Start, and add folder adding
// an empty folder below the last, which takes the focus and joins the order.
func TestWelcomeControls(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	w := rig.state

	assert.Equal(t, []welcomeControl{
		welcomeFolder, welcomeAddFolder, welcomeJellyfin, welcomeNavidrome, welcomePlex, welcomeRadio, welcomeTheme,
		welcomeAuto, welcomeDark, welcomeLight, welcomeSkip, welcomeStart,
	}, w.controls())
	assert.Equal(t, welcomeFolder, w.control())

	_, action := w.key(keymap.Enter, "")
	assert.Equal(t, welcomeStays, action)
	assert.Equal(t, welcomeAddFolder, w.control())

	w.key(keymap.Enter, "")
	require.Len(t, w.folders, 2)
	assert.Equal(t, 1, w.focus.At, "the new folder takes the focus")
	assert.Equal(t, len(w.controls()), w.focus.Count)

	w.key(keymap.PrevFocus, "")
	w.key(keymap.PrevFocus, "")
	assert.Equal(t, welcomeStart, w.control(), "the focus goes round to Start")
}

// TestWelcomeServerButtons covers Navidrome and Radio asking the model for their dialogs.
func TestWelcomeServerButtons(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)

	rig.focusOn(t, welcomeNavidrome)
	_, action := rig.state.key(keymap.Enter, "")
	assert.Equal(t, welcomeOpensNavidrome, action)

	rig.focusOn(t, welcomeRadio)
	_, action = rig.state.key(keymap.Enter, "")
	assert.Equal(t, welcomeOpensStation, action)

	rig.focusOn(t, welcomeJellyfin)
	_, action = rig.state.key(keymap.Enter, "")
	assert.Equal(t, welcomeOpensJellyfin, action)

	rig.focusOn(t, welcomePlex)
	_, action = rig.state.key(keymap.Enter, "")
	assert.Equal(t, welcomeOpensPlex, action)
}

// runBatch runs a command and the commands of the batches it returns, and returns what they
// deliver.
func runBatch(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var msgs []tea.Msg

	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			msgs = append(msgs, msg)
		}
	}

	return msgs
}
