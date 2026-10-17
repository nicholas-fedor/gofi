// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// mouseFlowRig returns the flow rig with the mouse on and the zones of its first frame kept.
func mouseFlowRig(t *testing.T, welcome bool) *flowRig {
	t.Helper()

	rig := newFlowRig(t, welcome)
	rig.model.opts.Mouse = true
	rig.model.keepZones()

	return rig
}

// cellOfZone returns the top left cell of the zone with tag on the frame on screen, failing the
// test when the frame has none.
func (r *flowRig) cellOfZone(t *testing.T, tag any) (int, int) {
	t.Helper()

	for _, zone := range r.model.pointer.zones {
		if zone.Tag == tag {
			return zone.Col, zone.Row
		}
	}

	require.Failf(t, "no zone with the tag", "%#v", tag)

	return 0, 0
}

// zoneRows returns the first and last rows the zones with tag cover on the frame on screen.
//

func (r *flowRig) zoneRows(t *testing.T, tag any) (first, last int) {
	t.Helper()

	first, last = -1, -1

	for _, zone := range r.model.pointer.zones {
		if zone.Tag != tag {
			continue
		}

		if first < 0 || zone.Row < first {
			first = zone.Row
		}

		last = max(last, zone.Row+zone.Height-1)
	}

	require.GreaterOrEqual(t, first, 0, "no zone with the tag %#v", tag)

	return first, last
}

// clickAt clicks a cell with the left button and runs every command the click starts.
func (r *flowRig) clickAt(t *testing.T, col, row int) {
	t.Helper()

	r.send(t, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
}

// clickZone clicks the top left cell of the zone with tag.
func (r *flowRig) clickZone(t *testing.T, tag any) {
	t.Helper()

	col, row := r.cellOfZone(t, tag)
	r.clickAt(t, col, row)
}

// TestFlowDialogClicks covers the mouse over the Add Navidrome / Subsonic dialog: a click on a
// field's label or fill focuses the field, a click on Test tests the login, the clicks and the
// wheel outside the dialog are dropped, and a click on Cancel closes it.
func TestFlowDialogClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, false)
	rig.send(t, tabPress(tabSources))
	rig.model.openAddSource()
	rig.model.keepZones()

	d, ok := rig.model.view.dialog.(*subsonicDialog)
	require.True(t, ok)

	label, fill := rig.zoneRows(t, formZone{index: subsonicPasswordControl})
	assert.Equal(t, label+1, fill, "the label and the fill take the clicks")

	col, _ := rig.cellOfZone(t, formZone{index: subsonicPasswordControl})
	rig.clickAt(t, col, fill)
	assert.Equal(t, subsonicPasswordControl, d.focus.At, "a click on the fill focuses the field")

	label, _ = rig.zoneRows(t, formZone{index: subsonicUserControl})
	rig.clickAt(t, col, label)
	assert.Equal(t, subsonicUserControl, d.focus.At, "a click on the label focuses the field")

	d.url, d.user = form.NewInput("https://music.home.lan"), form.NewInput("nick")
	d.password.Insert(boardPassword)

	rig.clickZone(t, formZone{index: subsonicTestControl})
	assert.Equal(t, loginStatus(nil, &rig.adder.login), d.status)

	active := rig.model.lineup.position()
	rig.clickZone(t, sourceZone{index: 1})
	assert.Equal(t, active, rig.model.lineup.position(), "a click outside the dialog is dropped")
	assert.NotNil(t, rig.model.view.dialog)

	rig.send(t, tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelDown, Mod: 0})
	assert.Equal(t, subsonicTestControl, d.focus.At, "the wheel is dropped")

	rig.clickZone(t, formZone{index: subsonicCancelControl})
	assert.Nil(t, rig.model.view.dialog)

	cmd, closed := d.Click(subsonicControls)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a place past the controls clicks nothing")
	assert.Nil(t, formZone{index: 0}.click(rig.model), "with no dialog open a click does nothing")
}

// TestStationDialogClicks covers a click on the Add station dialog's field focusing it and one
// on Add station adding the station.
func TestStationDialogClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, false)
	rig.model.openDialog(newStationDialog(rig.setup, rig.model.run))
	rig.model.keepZones()

	d, ok := rig.model.view.dialog.(*stationDialog)
	require.True(t, ok)

	rig.clickZone(t, formZone{index: stationURLControl})
	assert.Equal(t, stationURLControl, d.focus.At)

	d.name, d.url = form.NewInput("FIP"), form.NewInput("https://icecast.radiofrance.fr/fip-hifi.aac")
	rig.clickZone(t, formZone{index: stationFields + 1})

	assert.Nil(t, rig.model.view.dialog)
	assert.Len(t, rig.setup.stations, 1)

	cmd, closed := d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}

// TestWelcomeClicks covers the mouse over the first run: a click on a folder focuses it, one on
// an appearance picks it, one on Navidrome opens its dialog, whose clicks then go to it alone
// while the first run's are dropped, and one on Skip closes the first run. A click on the
// sidebar is dropped while the first run shows.
func TestWelcomeClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, true)
	w := rig.model.view.welcome

	rig.clickZone(t, w.zoneOf(welcomeDark))
	assert.Equal(t, appearanceDark, w.pick.mode)

	rig.clickZone(t, welcomeZone{index: 0})
	assert.Equal(t, welcomeFolder, w.control())

	rig.clickZone(t, w.zoneOf(welcomeTheme))
	assert.Equal(t, "catppuccin", w.pick.name, "a click on the picker picks the next theme")

	rig.clickZone(t, settingsZone{})
	assert.Nil(t, rig.model.view.settings, "a click on the sidebar is dropped")

	col, row := rig.cellOfZone(t, w.zoneOf(welcomeStart))

	rig.clickZone(t, w.zoneOf(welcomeNavidrome))
	require.IsType(t, &subsonicDialog{}, rig.model.view.dialog)

	rig.clickAt(t, col, row)
	assert.NotNil(t, rig.model.view.welcome, "Start under the dialog takes no click")
	assert.NotNil(t, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	rig.clickZone(t, w.zoneOf(welcomeSkip))
	assert.Nil(t, rig.model.view.welcome)

	cmd, action := w.click(len(w.controls()))
	assert.Nil(t, cmd)
	assert.Equal(t, welcomeStays, action)
	assert.Nil(t, welcomeZone{index: 0}.click(rig.model), "with no first run a click does nothing")
}

// TestFlowHolds covers the dialogs holding the mouse only in the layouts that draw them, and the
// zones a click on reaches the dialog on top.
func TestFlowHolds(t *testing.T) {
	t.Parallel()

	vw := view{welcome: nil, dialog: nil}
	assert.False(t, vw.flowHolds(120, 36))

	vw.welcome = &welcomeState{}
	assert.True(t, vw.flowHolds(120, 36))
	assert.False(t, vw.flowHolds(37, 12), "the mini layout draws no dialog")
	assert.True(t, vw.flowTakes(welcomeZone{index: 0}))
	assert.False(t, vw.flowTakes(formZone{index: 0}))
	assert.True(t, vw.flowTakes(dialog.BoxZone{}))
	assert.False(t, vw.flowTakes(nil))

	vw.dialog = &stationDialog{}
	assert.False(t, vw.flowTakes(welcomeZone{index: 0}))
	assert.True(t, vw.flowTakes(formZone{index: 0}))
}
