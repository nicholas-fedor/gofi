// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestAppearanceZones covers the Appearance section under the mouse. A click on a theme previews
// it with the focus on the theme list. The wheel moves the cursor and previews the theme under it.
// A double-click keeps the theme. A click on an appearance choice previews that appearance with
// the focus on the choice.
func TestAppearanceZones(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})
	rig.state.focus, rig.state.listFocus = focusAppearance, true

	cmd, ok := rig.state.Click(ThemeRowZone{Index: 4})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, focusThemes, rig.state.focus)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Latte", rig.state.choices[rig.state.list.Cursor].theme.Name)
	assert.NotEqual(t, rig.state.kept, rig.state.pick, "the click previews the theme")

	rig.state.focus = focusAppearance
	_, ok = rig.state.Scroll(ThemeRowZone{Index: 4}, keymap.Up)
	require.True(t, ok)
	assert.Equal(t, focusThemes, rig.state.focus)
	assert.Equal(t, "Catppuccin Mocha", rig.state.choices[rig.state.list.Cursor].theme.Name, "the wheel moves the cursor")

	cmd, ok = rig.state.DoubleClick(ThemeRowZone{Index: 4})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, rig.state.pick, rig.state.kept, "the double-click keeps the theme")
	assert.Equal(t, keptMsg{pick: rig.state.kept}, cmd())
	assert.Equal(t, "Catppuccin Latte", rig.state.choices[rig.state.list.Cursor].theme.Name)

	cmd, ok = rig.state.Click(AppearanceZone{Mode: theme.ModeLight})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, focusAppearance, rig.state.focus)
	assert.Equal(t, theme.ModeLight, rig.state.pick.Mode)

	cmd, _ = rig.state.Click(AppearanceZone{Mode: theme.ModeAuto})
	assert.NotNil(t, cmd, "auto asks the terminal for its background")
}
