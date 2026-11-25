// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
)

// emptyHost returns a host with no dialog open and no specs.
//
// Returns:
//   - *Host: the host.
func emptyHost() *Host {
	return NewHost(&HostDeps{Runtime: nil, Toasts: nil, Specs: nil, CloseSettings: nil, Repaint: nil})
}

// TestDialogClickWithoutDialog covers the clicks on a dialog's zones while no dialog shows.
//
// The host takes a click on a control and does nothing with it. It leaves a click on the box,
// which is no control.
func TestDialogClickWithoutDialog(t *testing.T) {
	t.Parallel()

	h := emptyHost()

	cmd, ours := h.dialogClick(ControlZone{Index: 0})
	assert.Nil(t, cmd, "with no dialog open a click does nothing")
	assert.True(t, ours)

	_, ours = h.dialogClick(box.Zone{})
	assert.False(t, ours, "the box is no control")
}

// TestBeneathClickWithoutFirstRun covers a click on the first run's controls while it does not
// show, which the host takes and does nothing with.
func TestBeneathClickWithoutFirstRun(t *testing.T) {
	t.Parallel()

	h := emptyHost()

	cmd, ok := h.beneathClick(BeneathZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd, "with no first run a click does nothing")
}

// TestFlowHolds covers the dialogs holding the mouse only in the layouts that draw them, and the
// zones a click on reaches the dialog on top.
func TestFlowHolds(t *testing.T) {
	t.Parallel()

	h := emptyHost()
	assert.False(t, h.Holds(120, 36))

	h.beneath = &fakeDialog{}
	assert.True(t, h.Holds(120, 36))
	assert.False(t, h.Holds(37, 12), "the mini layout draws no dialog")
	assert.True(t, h.Takes(BeneathZone{Index: 0}))
	assert.False(t, h.Takes(ControlZone{Index: 0}))
	assert.True(t, h.Takes(box.Zone{}))
	assert.False(t, h.Takes(nil))

	h.dialog = &fakeDialog{}
	assert.False(t, h.Takes(BeneathZone{Index: 0}))
	assert.True(t, h.Takes(ControlZone{Index: 0}))
}
