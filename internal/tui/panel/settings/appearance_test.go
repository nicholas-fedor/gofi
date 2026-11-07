// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSettingsAdd covers a theme just imported joining the list with the cursor on it. The theme
// paints the screen and is kept. The pick names it and keeps the appearance chosen.
func TestSettingsAdd(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	kept := settings.UserTheme(t)

	cmd := rig.state.Add(kept)
	require.NotNil(t, cmd)
	assert.Equal(t, keptMsg{pick: theme.Pick{Name: "dusk", Mode: theme.ModeAuto}}, cmd())

	assert.Equal(t, "dusk/"+theme.ModeAuto, rig.applied[len(rig.applied)-1])
	assert.Equal(t, kept, rig.state.choices[rig.state.list.Cursor].theme)
	assert.Equal(t, rig.state.pick, rig.state.kept)
}

// TestSettingsOffer covers themes read elsewhere joining the end of the list, with the pick and
// the cursor left where they were.
func TestSettingsOffer(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rows := len(rig.state.choices)
	pick, cursor := rig.state.pick, rig.state.list.Cursor

	rig.state.Offer([]*theme.Theme{settings.UserTheme(t)})

	require.Len(t, rig.state.choices, rows+1)
	assert.Equal(t, "dusk", rig.state.choices[rows].theme.ID)
	assert.Equal(t, pick, rig.state.pick)
	assert.Equal(t, cursor, rig.state.list.Cursor)
	assert.Empty(t, rig.applied, "nothing paints")
}

// TestSettingsPut covers a theme the theme editor saved. A new theme joins the end of the list as
// an import does. A changed theme takes the place of the theme of its ID. Each is painted and kept
// with the cursor on it.
func TestSettingsPut(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rows := len(rig.state.choices)
	saved := settings.UserTheme(t)

	assert.NotNil(t, rig.state.Put(saved))
	require.Len(t, rig.state.choices, rows+1)

	changed := settings.UserTheme(t)
	changed.Name = "Dusk 2"
	rig.pressAll("g")

	assert.Nil(t, rig.state.Put(changed), "the pick is kept already")
	require.Len(t, rig.state.choices, rows+1, "the theme of its ID gives way")
	assert.Same(t, changed, rig.state.choices[rows].theme)
	assert.Equal(t, rows, rig.state.list.Cursor, "the cursor goes back to it")
	assert.Equal(t, theme.Pick{Name: "dusk", Mode: theme.ModeAuto}, rig.state.kept)
	assert.Equal(t, "dusk/"+theme.ModeAuto, rig.applied[len(rig.applied)-1])
	assert.Equal(t, []theme.Pick{{Name: "dusk", Mode: theme.ModeAuto}}, rig.kept)
}

// TestSettingsStored covers the pick the settings hold after a change elsewhere becoming the one
// the view puts back as it closes, and a terminal that turns light moving the cursor to the
// theme the pick then paints with.
func TestSettingsStored(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)

	rig.state.Stored(theme.Pick{Name: "nord", Mode: theme.ModeDark})
	require.True(t, rig.state.Revert())
	assert.Equal(t, []string{"nord/" + theme.ModeDark}, rig.applied)
	assert.Equal(t, "nord", rig.state.choices[rig.state.list.Cursor].theme.ID)

	rig.state.Stored(theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
	rig.state.Revert()
	rig.state.Detect(theme.Light)
	assert.Equal(t, "gofi-light", rig.state.choices[rig.state.list.Cursor].theme.ID)
}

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
