// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestClick covers the Appearance section under the mouse.
//
// A click on a theme previews it with the focus on the theme list. The wheel moves the cursor and
// previews the theme under it. A double-click keeps the theme. A click on an appearance choice
// previews that appearance with the focus on the choice. The buttons ask for the theme editor on a
// copy and for the Import theme dialog, and a zone of no section is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: panelWidth, Height: panelHeight})
	rig.state.focus = focusAppearance

	cmd, ok := rig.state.Click(ThemeRowZone{Index: 6})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, focusThemes, rig.state.focus)
	assert.Equal(t, "Catppuccin Latte", rig.state.choices[rig.state.list.Cursor].theme.Name)
	assert.NotEqual(t, rig.state.kept, rig.state.pick, "the click previews the theme")

	rig.state.focus = focusAppearance
	rig.state.Scroll(keymap.Up)
	assert.Equal(t, focusThemes, rig.state.focus)
	assert.Equal(t, "Catppuccin Frappé", rig.state.choices[rig.state.list.Cursor].theme.Name, "the wheel moves the cursor")

	cmd, ok = rig.state.DoubleClick(ThemeRowZone{Index: 6})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, rig.state.pick, rig.state.kept, "the double-click keeps the theme")
	assert.Equal(t, keptMsg{pick: rig.state.kept}, cmd())

	_, ok = rig.state.DoubleClick(ChoiceZone{Mode: theme.ModeLight})
	assert.False(t, ok, "only a theme row takes a double-click")

	cmd, ok = rig.state.Click(ChoiceZone{Mode: theme.ModeLight})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, focusAppearance, rig.state.focus)
	assert.Equal(t, theme.ModeLight, rig.state.pick.Mode)

	latte := rig.state.choices[rig.state.list.Cursor].theme

	cmd, ok = rig.state.Click(newThemeZone{})
	require.True(t, ok)
	assert.Equal(t, ask.EditThemeMsg{Theme: latte, InPlace: false}, cmd())

	cmd, ok = rig.state.Click(ImportThemeZone{})
	require.True(t, ok)
	assert.Equal(t, ask.ImportThemeMsg{}, cmd())

	_, ok = rig.state.Click(struct{}{})
	assert.False(t, ok, "a zone of no section")
}
