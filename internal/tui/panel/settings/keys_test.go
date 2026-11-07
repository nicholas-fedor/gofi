// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"cmp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// TestSettingsThemeKeys covers the movement keys previewing the theme under the cursor at once.
// The preview names a family when the family paints with that theme. Left and right do nothing
// rather than seek, and other keys are left to the parent.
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
			assert.Equal(t, tt.cursor, rig.state.list.Cursor)
			assert.Equal(t, tt.applied, rig.applied)
			assert.Empty(t, rig.kept, "moving keeps nothing")
		})
	}
}

// TestSettingsAppearanceKeys covers down past the last theme focusing the appearance choice.
// Left and right preview the family variant for each appearance, and auto asks the terminal for
// its background. Up goes back to the list.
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
	assert.Equal(t, 8, rig.state.list.Cursor)
	assert.Empty(t, rig.applied, "moving between the controls paints nothing")

	rig.pressAll("up", "k", "k", "k", "k", "k")
	require.Equal(t, 3, rig.state.list.Cursor, "back on Catppuccin Mocha")

	rig.state.focus = focusAppearance
	rig.applied = nil

	cmd, handled := rig.pressAll("right", "right")
	assert.True(t, handled)
	assert.Nil(t, cmd)
	assert.Equal(t, theme.Pick{Name: "catppuccin", Mode: theme.ModeLight}, rig.state.pick)
	assert.Equal(t, 4, rig.state.list.Cursor, "light moves to Catppuccin Latte")
	assert.Equal(t, []string{"catppuccin/dark", "catppuccin/light"}, rig.applied)

	cmd, handled = rig.pressAll("right")
	assert.True(t, handled)
	assert.Nil(t, cmd, "light is the last choice")

	cmd, _ = rig.pressAll("h", "h")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.RequestBackgroundColor(), cmd(), "auto asks for the terminal background")
	assert.Equal(t, 3, rig.state.list.Cursor, "auto on a dark terminal is Catppuccin Mocha")

	rig.state.Detect(theme.Light)
	assert.Equal(t, 4, rig.state.list.Cursor, "a light terminal moves auto to Catppuccin Latte")

	_, handled = rig.pressAll("space")
	assert.False(t, handled)
}

// TestSettingsKeep covers enter keeping the pick, and enter with nothing new keeping nothing. Esc
// with nothing to put back goes back to the section list. A view with nothing to keep picks with
// keeps the pick for the session only.
func TestSettingsKeep(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)

	cmd, handled := rig.pressAll("enter")
	assert.True(t, handled)
	assert.Nil(t, cmd, "the kept pick is not written again")

	rig.pressAll("down", "down", "down")

	cmd, _ = rig.pressAll("enter")
	require.NotNil(t, cmd)
	assert.Equal(t, keptMsg{pick: theme.Pick{Name: "catppuccin", Mode: theme.ModeAuto}}, cmd())
	assert.Equal(t, []theme.Pick{{Name: "catppuccin", Mode: theme.ModeAuto}}, rig.kept)
	assert.Equal(t, theme.Pick{Name: "catppuccin", Mode: theme.ModeAuto}, rig.state.kept)

	_, handled = rig.pressAll("esc")
	assert.True(t, handled, "esc with nothing to put back goes back to the section list")
	assert.True(t, rig.state.listFocus)

	_, handled = rig.pressAll("esc")
	assert.False(t, handled, "esc in the section list is left to the parent")

	rig.pressAll("enter")
	require.False(t, rig.state.listFocus, "enter opens the Appearance section again")

	rig.state.deps.KeepPick = nil

	rig.pressAll("j")

	cmd, _ = rig.pressAll("enter")
	assert.Nil(t, cmd, "nothing keeps the pick")
	assert.Equal(t, rig.state.pick, rig.state.kept, "the session keeps it")
}

// TestSettingsRevert covers esc putting back the kept pick with its theme and appearance, and
// painting with it once.
func TestSettingsRevert(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.pressAll("down", "down", "down", "down")

	rig.state.focus = focusAppearance
	rig.pressAll("left")
	require.Equal(t, theme.Pick{Name: "catppuccin", Mode: theme.ModeDark}, rig.state.pick)
	rig.applied = nil

	cmd, handled := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.True(t, handled)
	assert.Equal(t, theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, rig.state.pick)
	assert.Equal(t, theme.ModeAuto, rig.state.chosen)
	assert.Equal(t, 0, rig.state.list.Cursor)
	assert.Equal(t, []string{"gofi/auto"}, rig.applied)
	assert.Empty(t, rig.kept)
	assert.False(t, rig.state.Revert(), "nothing is left to put back")
}

// TestSettingsPreviewPaintsTheCursorTheme covers every built-in theme the cursor lands on being
// the theme the caller paints with. It resolves each preview as the TUI's repaint does, under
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
		{theme.ModeAuto, theme.Dark},
		{theme.ModeAuto, theme.Light},
		{theme.ModeDark, theme.Light},
		{theme.ModeLight, theme.Dark},
	}

	for _, tt := range tests {
		t.Run(tt.mode+" on "+tt.detected.String(), func(t *testing.T) {
			t.Parallel()

			rig := newSettingsRig(t, builtin, theme.Pick{Name: "gofi", Mode: tt.mode})
			rig.state.Detect(tt.detected)

			for rig.state.list.Cursor < len(builtin)-1 {
				rig.pressAll("j")

				name, mode, _ := strings.Cut(rig.applied[len(rig.applied)-1], "/")
				forced := map[string]theme.Appearance{theme.ModeDark: theme.Dark, theme.ModeLight: theme.Light}[mode]

				painted, resolveErr := theme.Resolve(builtin, name, cmp.Or(forced, tt.detected))
				require.NoError(t, resolveErr)
				assert.Equal(t, builtin[rig.state.list.Cursor].ID, painted.ID, "preview %s/%s", name, mode)
			}
		})
	}
}

// TestAction covers the command that asks the caller for an action, with what it is for.
func TestAction(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ActionMsg{Act: ActionRescan}, action(ActionRescan)())
}

// TestThemeAsk covers i, n and e asking for the Import theme dialog and the theme editor on the
// theme under the cursor. e edits a theme the user saved in place and a built-in theme as a copy,
// n always opens a copy, and an empty list asks for no editor. Any other key asks for nothing.
func TestThemeAsk(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	builtin, ok := rig.state.Current()
	require.True(t, ok)

	asks := func(key string) tea.Msg {
		cmd, asked := rig.state.themeAsk(key)
		require.True(t, asked, key)
		require.NotNil(t, cmd, key)

		return cmd()
	}

	assert.Equal(t, panel.ImportThemeMsg{}, asks(keymap.Import))
	assert.Equal(t, panel.EditThemeMsg{Theme: builtin, InPlace: false}, asks(keymap.New))
	assert.Equal(t, panel.EditThemeMsg{Theme: builtin, InPlace: false}, asks(keymap.Edit))

	saved := settings.UserTheme(t)
	rig.state.Add(saved)
	assert.Equal(t, panel.EditThemeMsg{Theme: saved, InPlace: true}, asks(keymap.Edit))
	assert.Equal(t, panel.EditThemeMsg{Theme: saved, InPlace: false}, asks(keymap.New))

	cmd, ok := rig.state.themeAsk("x")
	assert.False(t, ok)
	assert.Nil(t, cmd)

	empty := newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto}).state
	assert.Nil(t, empty.editAsk(true), "an empty list asks for no editor")
}
