// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestWelcomeSkip covers Skip and esc putting the kept theme back and closing the dialog. They
// keep nothing it picked and record only that the first run was dismissed.
func TestWelcomeSkip(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.focusOn(t, Dark)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, Skip)
	cmd, action := r.dialog.Key(keymap.Enter, "")
	assert.Equal(t, Closes, action)
	assert.Equal(t, []tea.Msg{dismissedMsg{}}, runBatch(t, cmd))

	cmd, action = r.dialog.Key(keymap.Esc, "")
	assert.Equal(t, Closes, action)
	assert.Equal(t, []tea.Msg{dismissedMsg{}}, runBatch(t, cmd))

	assert.Equal(t, []string{"gofi/dark", "gofi/auto", "gofi/auto"}, r.applied)
	assert.Empty(t, r.kept)
	assert.Empty(t, r.themes)
	assert.Equal(t, 2, r.dismissals)

	r.dialog.deps.Dismiss = nil
	assert.Nil(t, r.dialog.skip(), "without a record the first run is dismissed for the session only")
}

// TestWelcomeStart covers Start keeping the folders that hold something, the picked theme and the
// dismissal of the first run.
func TestWelcomeStart(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.focusOn(t, AddFolder)
	r.dialog.Key(keymap.Enter, "")
	r.dialog.Paste("/mnt/nas/music")
	r.focusOn(t, AddFolder)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, Light)
	r.dialog.Key(keymap.Enter, "")

	r.focusOn(t, Start)
	cmd, action := r.dialog.Key(keymap.Enter, "")
	require.Equal(t, Closes, action)

	msgs := runBatch(t, cmd)
	assert.Contains(t, msgs, keptMsg{folders: []string{"~/Music", "/mnt/nas/music"}})
	assert.Contains(t, msgs, themeKeptMsg{pick: theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeLight}})
	assert.Contains(t, msgs, dismissedMsg{})

	assert.Equal(t, [][]string{{"~/Music", "/mnt/nas/music"}}, r.kept)
	assert.Equal(t, []string{"gofi/light"}, r.themes)
}

// TestWelcomeStartEmpty covers Start with no folder, which keeps none. It also covers Start
// without a keep of the theme or a record of the dismissal, which keeps nothing.
func TestWelcomeStartEmpty(t *testing.T) {
	t.Parallel()

	empty := newRig(t)
	empty.dialog.deps.KeepTheme, empty.dialog.deps.Dismiss = nil, nil
	empty.dialog.folders = []form.Input{form.NewInput("")}
	empty.focusOn(t, Start)

	cmd, _ := empty.dialog.Key(keymap.Enter, "")
	assert.Empty(t, runBatch(t, cmd))
	assert.Empty(t, empty.kept)
}
