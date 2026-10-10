// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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
			r.state.focus.at = i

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
		welcomeFolder, welcomeAddFolder, welcomeNavidrome, welcomeRadio, welcomeTheme, welcomeAuto, welcomeDark,
		welcomeLight, welcomeSkip, welcomeStart,
	}, w.controls())
	assert.Equal(t, welcomeFolder, w.control())

	_, action := w.key(enterKey, "")
	assert.Equal(t, welcomeStays, action)
	assert.Equal(t, welcomeAddFolder, w.control())

	w.key(enterKey, "")
	require.Len(t, w.folders, 2)
	assert.Equal(t, 1, w.focus.at, "the new folder takes the focus")
	assert.Equal(t, len(w.controls()), w.focus.count)

	w.key(prevFocusKey, "")
	w.key(prevFocusKey, "")
	assert.Equal(t, welcomeStart, w.control(), "the focus goes round to Start")
}

// TestWelcomeServerButtons covers Navidrome and Radio asking the model for their dialogs.
func TestWelcomeServerButtons(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)

	rig.focusOn(t, welcomeNavidrome)
	_, action := rig.state.key(enterKey, "")
	assert.Equal(t, welcomeOpensNavidrome, action)

	rig.focusOn(t, welcomeRadio)
	_, action = rig.state.key(enterKey, "")
	assert.Equal(t, welcomeOpensStation, action)
}

// TestWelcomeSkip covers Skip and esc putting the kept theme back and closing the dialog,
// keeping nothing it picked and recording only that the first run was dismissed.
func TestWelcomeSkip(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.focusOn(t, welcomeDark)
	rig.state.key(enterKey, "")

	rig.focusOn(t, welcomeSkip)
	cmd, action := rig.state.key(enterKey, "")
	assert.Equal(t, welcomeCloses, action)
	assert.Equal(t, []tea.Msg{welcomeDismissedMsg{err: nil}}, runBatch(t, cmd))

	cmd, action = rig.state.key(escKey, "")
	assert.Equal(t, welcomeCloses, action)

	rig.store.err = errFake
	assert.Equal(t, []tea.Msg{welcomeDismissedMsg{err: fmt.Errorf("set ui.first_run: %w", errFake)}}, runBatch(t, cmd))

	assert.Equal(t, []string{"gofi/dark", "gofi/auto", "gofi/auto"}, rig.applied)
	assert.Empty(t, rig.setup.kept)
	assert.Equal(t, []string{"ui.first_run=false", "ui.first_run=false"}, rig.store.writes)

	rig.state.store = nil
	assert.Nil(t, rig.state.skip(), "without a store the first run is dismissed for the session only")
}

// TestWelcomeStart covers Start keeping the folders that hold something and scanning them, and
// keeping the picked theme.
func TestWelcomeStart(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.focusOn(t, welcomeAddFolder)
	rig.state.key(enterKey, "")
	rig.state.paste("/mnt/nas/music")
	rig.focusOn(t, welcomeAddFolder)
	rig.state.key(enterKey, "")

	rig.focusOn(t, welcomeLight)
	rig.state.key(enterKey, "")

	rig.focusOn(t, welcomeStart)
	cmd, action := rig.state.key(enterKey, "")
	require.Equal(t, welcomeCloses, action)

	msgs := runBatch(t, cmd)
	assert.Contains(t, msgs, libraryScannedMsg{err: nil})
	assert.Contains(t, msgs, settingsSavedMsg{err: nil})
	assert.Contains(t, msgs, welcomeDismissedMsg{err: nil})

	assert.Equal(t, [][]string{{"~/Music", "/mnt/nas/music"}}, rig.setup.kept)
	assert.Equal(t, 1, rig.setup.scans)
	assert.ElementsMatch(t, []string{"ui.first_run=false", "ui.theme=gofi", "ui.appearance=light"}, rig.store.writes)
}

// TestWelcomeStartKeepFails covers Start whose folders cannot be kept, which scans nothing, and
// Start with no folder and no store, which keeps nothing.
func TestWelcomeStartKeepFails(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.setup.keepErr = errFake
	rig.focusOn(t, welcomeStart)

	cmd, _ := rig.state.key(enterKey, "")
	assert.Contains(t, runBatch(t, cmd), libraryScannedMsg{err: errFake})
	assert.Zero(t, rig.setup.scans)

	empty := newWelcomeRig(t)
	empty.state.store = nil
	empty.state.folders = []textField{newTextField("")}
	empty.focusOn(t, welcomeStart)

	cmd, _ = empty.state.key(enterKey, "")
	assert.Empty(t, runBatch(t, cmd))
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
