// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
)

// rescanButton is Rescan now's place among the buttons of the Library section's Music folders
// row.
const rescanButton = 1

// zoneRig returns the Settings view of a settings section board over a parsing store, with the
// section list in focus.
func zoneRig(t *testing.T, board string) *sectionRig {
	t.Helper()

	rig := newSectionRig(t, board)
	rig.state.listFocus = true

	return rig
}

// click clicks a zone of the view and requires the view to take it.
func (r *sectionRig) click(t *testing.T, tag any) []tea.Msg {
	t.Helper()

	cmd, ok := r.state.Click(tag)
	require.True(t, ok, "%T", tag)

	return r.land(t, cmd)
}

// TestSettingsZoneClicks covers clicks on the Settings view. A click on a section opens it. A
// click on a line moves the cursor to it with the focus on the section's controls. A click on a
// pill chooses it, and one on an arrow steps its stepper. A click on a button presses it.
func TestSettingsZoneClicks(t *testing.T) {
	t.Parallel()

	rig := zoneRig(t, "settings-playback-120x36")

	assert.Empty(t, rig.click(t, pane.LineZone{Stop: 3}))
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, 3, rig.state.stop())

	rig.click(t, pane.PillZone{Stop: 1, Pill: 3})
	assert.Equal(t, "auto", rig.state.values.Text(settings.ReplayGainKey))
	assert.Equal(t, 1, rig.state.stop())

	for name, tag := range map[string]any{
		"the chosen pill writes nothing": pane.PillZone{Stop: 1, Pill: 3},
		"no such pill":                   pane.PillZone{Stop: 1, Pill: 9},
		"a stepper has no pill":          pane.PillZone{Stop: 2, Pill: 0},
		"a choice has no arrow":          pane.StepZone{Stop: 1, By: 1},
		"no such line":                   pane.ButtonZone{Stop: 9, Button: 0},
	} {
		cmd, ok := rig.state.Click(tag)
		assert.True(t, ok, name)
		assert.Nil(t, cmd, name)
	}

	rig.click(t, pane.StepZone{Stop: 2, By: 1})
	assert.InDelta(t, 0.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9)

	rig.click(t, pane.PickerZone{Stop: 0})
	rig.click(t, pane.PickerItemZone{Index: 2})
	assert.Equal(t, "48000", rig.state.values.Text(settings.SampleRateKey), "the sample rate's menu chooses a rate")

	rig.state.listFocus = true
	rig.click(t, SectionZone{Section: SectionLibrary})
	assert.Equal(t, SectionLibrary, rig.state.section)
	assert.False(t, rig.state.listFocus)

	msgs := rig.click(t, pane.ButtonZone{Stop: 0, Button: rescanButton})
	assert.Equal(t, []tea.Msg{pane.ActionMsg{Act: pane.ActionRescan}}, msgs)
	assert.Equal(t, rescanButton, rig.state.button)

	cmd, ok := rig.state.Click(struct{}{})
	assert.False(t, ok, "a zone that is not the view's")
	assert.Nil(t, cmd)
}

// TestSettingsZoneScroll covers the wheel over a section's lines moving the cursor, as the arrow
// keys do. Over the Appearance section the wheel does nothing here, since its theme list takes it.
func TestSettingsZoneScroll(t *testing.T) {
	t.Parallel()

	rig := zoneRig(t, "settings-playback-120x36")

	cmd, ok := rig.state.Scroll(pane.LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, rig.state.stop())
	assert.False(t, rig.state.listFocus)

	rig.state.section = SectionAppearance
	cmd, ok = rig.state.Scroll(pane.LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = rig.state.Scroll(pane.PillZone{Stop: 0, Pill: 0}, keymap.Down)
	assert.False(t, ok, "a pill takes no wheel")

	_, ok = rig.state.DoubleClick(pane.LineZone{Stop: 0})
	assert.False(t, ok, "a line takes no double-click")
}

// TestAppearanceZones covers the Appearance section's zones through the Settings view.
//
// A click on a theme or an appearance choice, a step of the wheel over a theme and a double-click
// on one each move the focus from the section list to the section's controls, and reach the
// section. A click on a button the section asks with leaves the focus where it is.
func TestAppearanceZones(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})

	rig.state.listFocus = true
	cmd, ok := rig.state.Click(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Latte", current(t, rig.state).Name)
	assert.NotEmpty(t, rig.applied, "the click previews the theme")

	rig.state.listFocus = true
	_, ok = rig.state.Scroll(appearance.ThemeRowZone{Index: 6}, keymap.Up)
	require.True(t, ok)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Frappé", current(t, rig.state).Name, "the wheel moves the cursor")

	rig.state.listFocus = true
	cmd, ok = rig.state.DoubleClick(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, keptMsg{pick: rig.kept[len(rig.kept)-1]}, cmd(), "the double-click keeps the theme")
	assert.Equal(t, "Catppuccin Latte", current(t, rig.state).Name)

	rig.state.listFocus = true
	cmd, ok = rig.state.Click(appearance.ChoiceZone{Mode: theme.ModeLight})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, rig.state.listFocus)

	cmd, ok = rig.state.Click(appearance.ChoiceZone{Mode: theme.ModeAuto})
	require.True(t, ok)
	assert.NotNil(t, cmd, "auto asks the terminal for its background")

	rig.state.listFocus = true
	_, ok = rig.state.Click(appearance.ImportThemeZone{})
	require.True(t, ok)
	assert.True(t, rig.state.listFocus, "a button leaves the focus on the section list")
}

// current returns the theme under the cursor of the Appearance section's theme list.
func current(t *testing.T, state *State) *theme.Theme {
	t.Helper()

	chosen, ok := state.appearance.Current()
	require.True(t, ok)

	return chosen
}
