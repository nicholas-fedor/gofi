// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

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

	assert.Empty(t, rig.click(t, LineZone{Stop: 3}))
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, 3, rig.state.stop())

	rig.click(t, PillZone{Stop: 1, Pill: 3})
	assert.Equal(t, "auto", rig.state.values.text(settings.ReplayGainKey))
	assert.Equal(t, 1, rig.state.stop())

	for name, tag := range map[string]any{
		"the chosen pill writes nothing": PillZone{Stop: 1, Pill: 3},
		"no such pill":                   PillZone{Stop: 1, Pill: 9},
		"a stepper has no pill":          PillZone{Stop: 2, Pill: 0},
		"a choice has no arrow":          StepZone{Stop: 1, By: 1},
		"no such line":                   ButtonZone{Stop: 9, Button: 0},
	} {
		cmd, ok := rig.state.Click(tag)
		assert.True(t, ok, name)
		assert.Nil(t, cmd, name)
	}

	rig.click(t, StepZone{Stop: 2, By: 1})
	assert.InDelta(t, 0.5, rig.state.values.number(settings.ReplayGainPreampKey), 1e-9)

	rig.click(t, PickerZone{Stop: 0})
	rig.click(t, PickerItemZone{Index: 2})
	assert.Equal(t, "48000", rig.state.values.text(settings.SampleRateKey), "the sample rate's menu chooses a rate")

	rig.state.listFocus = true
	rig.click(t, SectionZone{Section: SectionLibrary})
	assert.Equal(t, SectionLibrary, rig.state.section)
	assert.False(t, rig.state.listFocus)

	msgs := rig.click(t, ButtonZone{Stop: 0, Button: rescanButton})
	assert.Equal(t, []tea.Msg{ActionMsg{Act: ActionRescan}}, msgs)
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

	cmd, ok := rig.state.Scroll(LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, rig.state.stop())
	assert.False(t, rig.state.listFocus)

	rig.state.section = SectionAppearance
	cmd, ok = rig.state.Scroll(LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = rig.state.Scroll(PillZone{Stop: 0, Pill: 0}, keymap.Down)
	assert.False(t, ok, "a pill takes no wheel")

	_, ok = rig.state.DoubleClick(LineZone{Stop: 0})
	assert.False(t, ok, "a line takes no double-click")
}
