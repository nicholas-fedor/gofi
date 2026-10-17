// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// zoneModel returns a model whose Settings view shows a settings section board over a parsing
// store, with the section list in focus.
func zoneModel(t *testing.T, board string) (*Model, *sectionRig) {
	t.Helper()

	m, _ := settingsModel(t, nil)
	rig := newSectionRig(t, board)
	rig.state.listFocus = true
	m.view.settings = rig.state

	return m, rig
}

// TestSettingsZoneClicks covers clicks on the Settings view: a section opens it, a line moves
// the cursor to it with the focus on the section's controls, a pill chooses it, an arrow steps
// its stepper, and a button presses it.
func TestSettingsZoneClicks(t *testing.T) {
	t.Parallel()

	m, rig := zoneModel(t, "settings-playback-120x36")

	assert.Nil(t, settingsLineZone{stop: 3}.click(m))
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, 3, rig.state.stop())

	rig.land(t, settingsPillZone{stop: 1, pill: 3}.click(m))
	assert.Equal(t, "auto", rig.state.values.text(replayGainKey))
	assert.Equal(t, 1, rig.state.stop())
	assert.Nil(t, settingsPillZone{stop: 1, pill: 3}.click(m), "the chosen pill writes nothing")
	assert.Nil(t, settingsPillZone{stop: 1, pill: 9}.click(m), "no such pill")
	assert.Nil(t, settingsPillZone{stop: 2, pill: 0}.click(m), "a stepper has no pill")

	rig.land(t, settingsStepZone{stop: 2, by: 1}.click(m))
	assert.InDelta(t, 0.5, rig.state.values.number(preampKey), 1e-9)
	assert.Nil(t, settingsStepZone{stop: 1, by: 1}.click(m), "a choice has no arrow")

	rig.state.listFocus = true
	rig.land(t, settingsSectionZone{section: sectionLibrary}.click(m))
	assert.Equal(t, sectionLibrary, rig.state.section)
	assert.False(t, rig.state.listFocus)

	cmd := settingsButtonZone{stop: 0, button: rescanButton}.click(m)
	require.NotNil(t, cmd)
	assert.Equal(t, settingsActionMsg{arg: "", act: actionRescan}, cmd())
	assert.Equal(t, rescanButton, rig.state.button)
	assert.Nil(t, settingsButtonZone{stop: 9, button: 0}.click(m), "no such line")
}

// TestSettingsZoneScroll covers the wheel over a section's lines moving the cursor, as the
// arrow keys do, and doing nothing over the Appearance section, whose theme list takes it.
func TestSettingsZoneScroll(t *testing.T) {
	t.Parallel()

	m, rig := zoneModel(t, "settings-playback-120x36")

	assert.Nil(t, settingsLineZone{stop: 0}.scroll(m, keymap.Down))
	assert.Equal(t, 2, rig.state.stop())
	assert.False(t, rig.state.listFocus)

	rig.state.section = sectionAppearance
	assert.Nil(t, settingsLineZone{stop: 0}.scroll(m, keymap.Down))
}

// TestSettingsZonesWithoutTheView covers clicks on the Settings view's zones once it closed:
// they do nothing.
func TestSettingsZonesWithoutTheView(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	m.closeSettings()

	for _, zone := range []clicker{
		settingsSectionZone{section: 0},
		settingsLineZone{stop: 0},
		settingsPillZone{stop: 0, pill: 0},
		settingsStepZone{stop: 0, by: 1},
		settingsButtonZone{stop: 0, button: 0},
	} {
		assert.Nil(t, zone.click(m), "%T", zone)
	}

	assert.Nil(t, settingsLineZone{stop: 0}.scroll(m, keymap.Up))
}

// TestSettingsMouse covers the Settings view in the model under the mouse: a click on a section
// of the list opens it and names the breadcrumb.
func TestSettingsMouse(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	var at tea.Mouse

	for _, zone := range m.pointer.zones {
		if zone.Tag == (settingsSectionZone{section: sectionAdvanced}) {
			at = tea.Mouse{X: zone.Col, Y: zone.Row, Button: tea.MouseLeft, Mod: 0}
		}
	}

	require.NotZero(t, at.Y, "the Advanced section takes clicks")

	update(m, tea.MouseClickMsg(at))
	assert.Equal(t, []string{settingsCopy, "Advanced"}, crumbsOf(&m.view))
	assert.False(t, m.view.settings.listFocus)
}
