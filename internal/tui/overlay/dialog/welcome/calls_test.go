// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestWelcomeLandOthers covers messages that are not the dialog's being left to the caller.
func TestWelcomeLandOthers(t *testing.T) {
	t.Parallel()

	r := newRig(t)

	cmd, closed, ok := r.dialog.Land(tea.FocusMsg{})
	assert.False(t, ok)
	assert.False(t, closed)
	assert.Nil(t, cmd)
}

// TestWelcomeSkip covers Skip and esc putting the kept theme back and closing the dialog. They
// keep nothing it picked and record only that the first run was dismissed.
func TestWelcomeSkip(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.focusOn(t, darkControl)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, skipControl)
	cmd, closed := r.dialog.Key(keymap.Enter, "")
	assert.True(t, closed)
	assert.Equal(t, []tea.Msg{dismissedMsg{err: nil}}, designtest.RunCmds(cmd))

	cmd, closed = r.dialog.Key(keymap.Esc, "")
	assert.True(t, closed)
	assert.Equal(t, []tea.Msg{dismissedMsg{err: nil}}, designtest.RunCmds(cmd))

	assert.Equal(t, []string{"gofi/dark", "gofi/auto", "gofi/auto"}, r.applied)
	assert.Empty(t, r.kept)
	assert.Empty(t, r.themes)
	assert.Equal(t, 2, r.dismissals)

	r.dialog.deps.Settings = nil
	assert.Nil(t, r.dialog.skip(), "without settings the first run is dismissed for the session only")
}

// TestWelcomeStart covers Start keeping the folders that hold something and scanning them, and
// keeping the picked theme and the dismissal of the first run.
func TestWelcomeStart(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.focusOn(t, addFolderControl)
	r.dialog.Key(keymap.Enter, "")
	r.dialog.Paste("/mnt/nas/music")
	r.focusOn(t, addFolderControl)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, lightControl)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, startControl)
	cmd, closed := r.dialog.Key(keymap.Enter, "")
	require.True(t, closed)

	msgs := designtest.RunCmds(cmd)
	assert.Contains(t, msgs, ask.ScannedMsg{Err: nil, Changed: true})
	assert.Contains(t, msgs, themeKeptMsg{pick: theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeLight}})
	assert.Contains(t, msgs, dismissedMsg{err: nil})

	assert.Equal(t, [][]string{{"~/Music", "/mnt/nas/music"}}, r.kept)
	assert.Equal(t, 1, r.scans)
	assert.Equal(t, 1, r.dismissals)
	assert.Equal(t, []string{"gofi/light"}, r.themes)
}

// TestWelcomeStartEmpty covers Start with no folder, which keeps none. It also covers Start
// without settings, which keeps nothing.
func TestWelcomeStartEmpty(t *testing.T) {
	t.Parallel()

	empty := newRig(t)
	empty.dialog.deps.KeepTheme, empty.dialog.deps.Settings = nil, nil
	empty.dialog.folders = []form.Input{form.NewInput("")}
	empty.focusOn(t, startControl)

	cmd, _ := empty.dialog.Key(keymap.Enter, "")
	assert.Empty(t, designtest.RunCmds(cmd))
	assert.Empty(t, empty.kept)
}

// TestWelcomeStartFails covers Start whose keep of the folders fails, which scans nothing and
// delivers the failure as the scan's. It also covers Start whose record of the dismissal fails,
// whose error includes the setting's key.
func TestWelcomeStartFails(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.keepErr, r.setErr = errFake, errFake
	r.focusOn(t, startControl)

	cmd, _ := r.dialog.Key(keymap.Enter, "")
	msgs := designtest.RunCmds(cmd)

	assert.Contains(t, msgs, ask.ScannedMsg{Err: errFake, Changed: false})
	assert.Zero(t, r.scans)

	var dismissed dismissedMsg

	for _, msg := range msgs {
		if each, ok := msg.(dismissedMsg); ok {
			dismissed = each
		}
	}

	require.ErrorIs(t, dismissed.err, errFake)
	assert.Contains(t, dismissed.err.Error(), settings.FirstRunKey)
}
