// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestWelcomeSkip covers Skip and esc putting the kept theme back and closing the dialog,
// keeping nothing it picked and recording only that the first run was dismissed.
func TestWelcomeSkip(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.focusOn(t, welcomeDark)
	rig.state.key(keymap.Enter, "")

	rig.focusOn(t, welcomeSkip)
	cmd, action := rig.state.key(keymap.Enter, "")
	assert.Equal(t, welcomeCloses, action)
	assert.Equal(t, []tea.Msg{welcomeDismissedMsg{err: nil}}, runBatch(t, cmd))

	cmd, action = rig.state.key(keymap.Esc, "")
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
	rig.state.key(keymap.Enter, "")
	rig.state.paste("/mnt/nas/music")
	rig.focusOn(t, welcomeAddFolder)
	rig.state.key(keymap.Enter, "")

	rig.focusOn(t, welcomeLight)
	rig.state.key(keymap.Enter, "")

	rig.focusOn(t, welcomeStart)
	cmd, action := rig.state.key(keymap.Enter, "")
	require.Equal(t, welcomeCloses, action)

	msgs := runBatch(t, cmd)
	assert.Contains(t, msgs, libraryScannedMsg{err: nil, changed: true})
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

	cmd, _ := rig.state.key(keymap.Enter, "")
	assert.Contains(t, runBatch(t, cmd), libraryScannedMsg{err: errFake, changed: false})
	assert.Zero(t, rig.setup.scans)

	empty := newWelcomeRig(t)
	empty.state.store = nil
	empty.state.folders = []form.Input{form.NewInput("")}
	empty.focusOn(t, welcomeStart)

	cmd, _ = empty.state.key(keymap.Enter, "")
	assert.Empty(t, runBatch(t, cmd))
}
