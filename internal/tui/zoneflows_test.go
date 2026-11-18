// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
)

// TestDialogClickWithoutDialog covers the clicks on a dialog's zones while no dialog shows.
//
// The model takes a click on a control and does nothing with it. It leaves a click on the box,
// which is no control.
func TestDialogClickWithoutDialog(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	cmd, ours := m.dialogClick(dialog.ControlZone{Index: 0})
	assert.Nil(t, cmd, "with no dialog open a click does nothing")
	assert.True(t, ours)

	_, ours = m.dialogClick(box.Zone{})
	assert.False(t, ours, "the box is no control")
}

// TestBeneathClickWithoutFirstRun covers a click on the first run's controls while it does not
// show, which the model takes and does nothing with.
func TestBeneathClickWithoutFirstRun(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	cmd, ok := m.beneathClick(dialog.BeneathZone{Index: 0})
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
