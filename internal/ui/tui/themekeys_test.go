// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestSettingsThemeKeys covers the movement keys previewing the theme under the cursor at once,
// naming a family when the family paints with that theme, left and right doing nothing rather
// than seek, and leaving other keys to the parent.
func TestSettingsThemeKeys(t *testing.T) {
	t.Parallel()

	// tests lists key presses, the cursor after them and the previews they paint.
	tests := []struct {
		name    string
		keys    []string
		cursor  int
		applied []string
		handled bool
	}{
		{"down to a light variant", []string{"j"}, 1, []string{"gofi/light"}, true},
		{
			"down to a dark family",
			[]string{"down", "down", "down"},
			3,
			[]string{"gofi/light", theme.TerminalID + "/auto", "catppuccin/auto"},
			true,
		},
		{"end", []string{"G"}, 8, []string{"dracula/auto"}, true},
		{"up at the top", []string{"up"}, 0, nil, true},
		{"page down", []string{"pgdown"}, 8, []string{"dracula/auto"}, true},
		{"left, held from the seek", []string{"left"}, 0, nil, true},
		{"play key", []string{"space"}, 0, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newBoardRig(t)
			cmd, handled := rig.pressAll(tt.keys...)

			assert.Nil(t, cmd)
			assert.Equal(t, tt.handled, handled)
			assert.Equal(t, tt.cursor, rig.state.list.cursor)
			assert.Equal(t, tt.applied, rig.applied)
			assert.Empty(t, rig.store.writes, "moving writes nothing")
		})
	}
}

// TestSettingsAppearanceKeys covers down past the last theme focusing the appearance choice,
// left and right previewing the family variant for each appearance, auto asking the terminal
// for its background, and up going back to the list.
func TestSettingsAppearanceKeys(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.pressAll("down", "down", "down", "G")
	rig.applied = nil

	rig.pressAll("down")
	require.Equal(t, focusAppearance, rig.state.focus)

	_, handled := rig.pressAll("G")
	assert.False(t, handled, "the choice has no use for list keys")

	rig.pressAll("k", "j")
	assert.Equal(t, focusAppearance, rig.state.focus, "up leaves the choice and down comes back")
	assert.Equal(t, 8, rig.state.list.cursor)
	assert.Empty(t, rig.applied, "moving between the controls paints nothing")

	rig.pressAll("up", "k", "k", "k", "k", "k")
	require.Equal(t, 3, rig.state.list.cursor, "back on Catppuccin Mocha")

	rig.state.focus = focusAppearance
	rig.applied = nil

	cmd, handled := rig.pressAll("right", "right")
	assert.True(t, handled)
	assert.Nil(t, cmd)
	assert.Equal(t, themePick{name: "catppuccin", mode: appearanceLight}, rig.state.pick)
	assert.Equal(t, 4, rig.state.list.cursor, "light moves to Catppuccin Latte")
	assert.Equal(t, []string{"catppuccin/dark", "catppuccin/light"}, rig.applied)

	cmd, handled = rig.pressAll("right")
	assert.True(t, handled)
	assert.Nil(t, cmd, "light is the last choice")

	cmd, _ = rig.pressAll("h", "h")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.RequestBackgroundColor(), cmd(), "auto asks for the terminal background")
	assert.Equal(t, 3, rig.state.list.cursor, "auto on a dark terminal is Catppuccin Mocha")

	rig.state.detect(theme.Light)
	assert.Equal(t, 4, rig.state.list.cursor, "a light terminal moves auto to Catppuccin Latte")

	_, handled = rig.pressAll("space")
	assert.False(t, handled)
}

// TestSettingsKeep covers enter keeping the pick and writing both settings, enter with nothing
// new writing nothing, esc with nothing to put back going back to the section list, and a
// failed write coming back wrapped in the saved message.
func TestSettingsKeep(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)

	cmd, handled := rig.pressAll("enter")
	assert.True(t, handled)
	assert.Nil(t, cmd, "the kept pick is not written again")

	rig.pressAll("down", "down", "down")

	cmd, _ = rig.pressAll("enter")
	require.NotNil(t, cmd)
	assert.Equal(t, settingsSavedMsg{err: nil}, cmd())
	assert.Equal(t, []string{"ui.theme=catppuccin", "ui.appearance=auto"}, rig.store.writes)
	assert.Equal(t, themePick{name: "catppuccin", mode: appearanceAuto}, rig.state.kept)

	_, handled = rig.pressAll("esc")
	assert.True(t, handled, "esc with nothing to put back goes back to the section list")
	assert.True(t, rig.state.listFocus)

	_, handled = rig.pressAll("esc")
	assert.False(t, handled, "esc in the section list is left to the parent")

	rig.pressAll("enter")
	require.False(t, rig.state.listFocus, "enter opens the Appearance section again")

	failed := errors.New("disk full")
	rig.store.err = failed

	rig.pressAll("j")

	cmd, _ = rig.pressAll("enter")
	require.NotNil(t, cmd)

	msg, ok := cmd().(settingsSavedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, failed)
	assert.Contains(t, msg.err.Error(), "keep theme")
}

// TestSettingsRevert covers esc putting back the kept pick, its theme and appearance, and
// painting with it once.
func TestSettingsRevert(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.pressAll("down", "down", "down", "down")

	rig.state.focus = focusAppearance
	rig.pressAll("left")
	require.Equal(t, themePick{name: "catppuccin", mode: appearanceDark}, rig.state.pick)
	rig.applied = nil

	cmd, handled := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.True(t, handled)
	assert.Equal(t, themePick{name: "gofi", mode: appearanceAuto}, rig.state.pick)
	assert.Equal(t, appearanceAuto, rig.state.chosen)
	assert.Equal(t, 0, rig.state.list.cursor)
	assert.Equal(t, []string{"gofi/auto"}, rig.applied)
	assert.Empty(t, rig.store.writes)
	assert.False(t, rig.state.revert(), "nothing is left to put back")
}

// TestSettingsPreviewPaintsTheCursorTheme covers every built-in theme the cursor lands on being
// the theme the parent paints with, resolving each preview as the model's repaint does, under
// each appearance on a dark and a light terminal.
func TestSettingsPreviewPaintsTheCursorTheme(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	// tests lists the kept appearance and the terminal's appearance.
	tests := []struct {
		mode     string
		detected theme.Appearance
	}{
		{appearanceAuto, theme.Dark},
		{appearanceAuto, theme.Light},
		{appearanceDark, theme.Light},
		{appearanceLight, theme.Dark},
	}

	for _, tt := range tests {
		t.Run(tt.mode+" on "+tt.detected.String(), func(t *testing.T) {
			t.Parallel()

			rig := newSettingsRig(t, builtin, themePick{name: "gofi", mode: tt.mode})
			rig.state.detect(tt.detected)

			for rig.state.list.cursor < len(builtin)-1 {
				rig.pressAll("j")

				name, mode, _ := strings.Cut(rig.applied[len(rig.applied)-1], "/")
				forced := map[string]theme.Appearance{appearanceDark: theme.Dark, appearanceLight: theme.Light}[mode]

				painted, resolveErr := theme.Resolve(builtin, name, cmp.Or(forced, tt.detected))
				require.NoError(t, resolveErr)
				assert.Equal(t, builtin[rig.state.list.cursor].ID, painted.ID, "preview %s/%s", name, mode)
			}
		})
	}
}
