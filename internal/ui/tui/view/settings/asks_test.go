// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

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

	assert.Equal(t, view.ImportThemeMsg{}, asks(keymap.Import))
	assert.Equal(t, view.EditThemeMsg{Theme: builtin, InPlace: false}, asks(keymap.New))
	assert.Equal(t, view.EditThemeMsg{Theme: builtin, InPlace: false}, asks(keymap.Edit))

	saved := designtest.UserTheme(t)
	rig.state.Add(saved)
	assert.Equal(t, view.EditThemeMsg{Theme: saved, InPlace: true}, asks(keymap.Edit))
	assert.Equal(t, view.EditThemeMsg{Theme: saved, InPlace: false}, asks(keymap.New))

	cmd, ok := rig.state.themeAsk("x")
	assert.False(t, ok)
	assert.Nil(t, cmd)

	empty := newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto}).state
	assert.Nil(t, empty.editAsk(true), "an empty list asks for no editor")
}
