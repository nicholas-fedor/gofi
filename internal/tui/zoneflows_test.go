// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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

// TestFlowDialogClicks covers the mouse over the Add Navidrome / Subsonic dialog. A click on a
// field's label or fill focuses the field. A click on Test tests the login. The clicks and the
// wheel outside the dialog are dropped. A click on Cancel closes the dialog.
func TestFlowDialogClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, false)
	rig.send(t, tabPress(panelview.TabSources))
	openFlow(t, rig.model, ask.AddSourceMsg{Kind: accountdialog.Subsonic().Name})
	rig.model.keepZones()

	d, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	label, fill := rig.zoneRows(t, dialog.ControlZone{Index: d.Control(signin.FieldPassword)})
	assert.Equal(t, label+1, fill, "the label and the fill take the clicks")

	col, _ := rig.cellOfZone(t, dialog.ControlZone{Index: d.Control(signin.FieldPassword)})
	rig.clickAt(t, col, fill)
	assert.Equal(t, d.Control(signin.FieldPassword), d.Focus(), "a click on the fill focuses the field")

	label, _ = rig.zoneRows(t, dialog.ControlZone{Index: d.Control(signin.FieldUser)})
	rig.clickAt(t, col, label)
	assert.Equal(t, d.Control(signin.FieldUser), d.Focus(), "a click on the label focuses the field")

	rig.send(t, tea.PasteMsg{Content: "nick"})
	rig.clickAt(t, col, fill)
	rig.send(t, tea.PasteMsg{Content: designtest.BoardPassword})
	rig.clickZone(t, dialog.ControlZone{Index: d.Control(signin.FieldURL)})
	rig.send(t, tea.PasteMsg{Content: "https://music.home.lan"})

	rig.clickZone(t, dialog.ControlZone{Index: d.Control(accountdialog.TestControl)})
	assert.Equal(t, "Connected · Navidrome 0.58 · 2,104 albums", d.Status().Text)

	active := activeIndex(rig.model)
	rig.clickZone(t, chrome.SourceZone{Index: 1})
	assert.Equal(t, active, activeIndex(rig.model), "a click outside the dialog is dropped")
	assert.NotNil(t, rig.model.view.dialog)

	rig.send(t, tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelDown, Mod: 0})
	assert.Equal(t, d.Control(accountdialog.TestControl), d.Focus(), "the wheel is dropped")

	rig.clickZone(t, dialog.ControlZone{Index: d.Control(accountdialog.CancelControl)})
	assert.Nil(t, rig.model.view.dialog)

	cmd, closed := d.Click(d.Control(accountdialog.ActionControl) + 1)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a place past the controls clicks nothing")
	cmd, ours := rig.model.dialogClick(dialog.ControlZone{Index: 0})
	assert.Nil(t, cmd, "with no dialog open a click does nothing")
	assert.True(t, ours)

	_, ours = rig.model.dialogClick(box.Zone{})
	assert.False(t, ours, "the box is no control")
}

// TestStationDialogClicks covers a click on the Add station dialog's field focusing it and one
// on Add station adding the station.
func TestStationDialogClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, false)
	rig.model.openDialog(stationdialog.New(stationdialog.Deps{
		Adder: rig.setup, Editor: nil, Remover: nil, Run: rig.model.run,
	}))
	rig.model.keepZones()

	d, ok := rig.model.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)

	rig.clickZone(t, dialog.ControlZone{Index: stationdialog.URLControl})
	assert.Equal(t, stationdialog.URLControl, d.Focus())

	d.Paste("https://icecast.radiofrance.fr/fip-hifi.aac")
	rig.clickZone(t, dialog.ControlZone{Index: stationdialog.NameControl})
	d.Paste("FIP")
	rig.clickZone(t, dialog.ControlZone{Index: stationdialog.Fields + 1})

	assert.Nil(t, rig.model.view.dialog)
	assert.Len(t, rig.setup.stations, 1)

	cmd, closed := d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}

// TestWelcomeClicks covers the mouse over the first run. A click on a folder focuses it, and one on
// an appearance picks it. A click on Navidrome opens its dialog, whose clicks then go to it alone
// while the first run's are dropped. A click on Skip closes the first run. A click on the sidebar
// is dropped while the first run shows.
func TestWelcomeClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, true)
	w := welcomeOf(t, rig.model)

	rig.clickZone(t, w.ZoneOf(welcomedialog.Dark))
	assert.Equal(t, theme.ModeDark, rig.model.opts.Appearance)

	rig.clickZone(t, dialog.BeneathZone{Index: 0})
	assert.Equal(t, welcomedialog.Folder, w.Focused())

	rig.clickZone(t, w.ZoneOf(welcomedialog.Theme))
	assert.Equal(t, "catppuccin", rig.model.opts.Theme, "a click on the picker picks the next theme")

	rig.clickZone(t, chrome.SettingsZone{})
	assert.Nil(t, rig.model.view.settings, "a click on the sidebar is dropped")

	col, row := rig.cellOfZone(t, w.ZoneOf(welcomedialog.Start))

	rig.clickZone(t, w.ZoneOf(welcomedialog.Navidrome))
	require.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.clickAt(t, col, row)
	assert.NotNil(t, rig.model.view.welcome, "Start under the dialog takes no click")
	assert.NotNil(t, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	rig.clickZone(t, w.ZoneOf(welcomedialog.Skip))
	assert.Nil(t, rig.model.view.welcome)

	cmd, closed := w.Click(w.ZoneOf(welcomedialog.Start).Index + 1)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	cmd, ok := rig.model.beneathClick(dialog.BeneathZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd, "with no first run a click does nothing")
}

// TestFlowHolds covers the dialogs holding the mouse only in the layouts that draw them, and the
// zones a click on reaches the dialog on top.
func TestFlowHolds(t *testing.T) {
	t.Parallel()

	vw := view{tabs: tabSpecs(), welcome: nil, dialog: nil}
	assert.False(t, vw.flowHolds(120, 36))

	vw.welcome = &welcomedialog.Dialog{}
	assert.True(t, vw.flowHolds(120, 36))
	assert.False(t, vw.flowHolds(37, 12), "the mini layout draws no dialog")
	assert.True(t, vw.flowTakes(dialog.BeneathZone{Index: 0}))
	assert.False(t, vw.flowTakes(dialog.ControlZone{Index: 0}))
	assert.True(t, vw.flowTakes(box.Zone{}))
	assert.False(t, vw.flowTakes(nil))

	vw.dialog = &stationdialog.Dialog{}
	assert.False(t, vw.flowTakes(dialog.BeneathZone{Index: 0}))
	assert.True(t, vw.flowTakes(dialog.ControlZone{Index: 0}))
}
