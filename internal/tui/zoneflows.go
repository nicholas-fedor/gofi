// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
)

// flowHolds reports whether a flow dialog or the Welcome dialog shows, in a layout that draws
// them. The mouse then reaches only the dialog on top.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a dialog of the flows holds the mouse.
func (vw *view) flowHolds(width, height int) bool {
	return vw.dialogShows(width, height) || (layout.Browses(layout.For(width, height)) && vw.welcome != nil)
}

// flowTakes reports whether a click on a zone reaches the dialog of the flows on top: the open
// flow dialog, or the Welcome dialog when no flow dialog shows over it. A dialog's box takes the
// click and does nothing with it.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: whether the click reaches the dialog on top.
func (vw *view) flowTakes(tag any) bool {
	switch tag.(type) {
	case box.Zone:
		return true
	case dialog.ControlZone, themeeditordialog.Zone:
		return vw.dialog != nil
	case dialog.BeneathZone:
		return vw.dialog == nil
	default:
		return false
	}
}

// dialogClick hands a click to the open flow dialog when it hit one of the dialog's controls, which
// focuses the control. The click presses the control when it is a button, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of a dialog.
func (m *Model) dialogClick(tag any) (tea.Cmd, bool) {
	control, ok := tag.(dialog.ControlZone)
	if !ok {
		return nil, false
	}

	if m.view.dialog == nil {
		return nil, true
	}

	cmd, closed := m.view.dialog.Click(control.Index)
	if closed {
		m.closeDialog()
	}

	return cmd, true
}

// beneathClick hands a click to the dialog beneath the others when it hit one of that dialog's
// controls, which focuses the control. The click presses the control when it is not a field, as
// enter does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of the dialog beneath the others.
func (m *Model) beneathClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(dialog.BeneathZone)
	if !ok {
		return nil, false
	}

	if m.view.welcome == nil {
		return nil, true
	}

	cmd, closed := m.view.welcome.Click(zone.Index)
	if closed {
		m.closeWelcome()
	}

	return cmd, true
}
