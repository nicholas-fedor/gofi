// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// welcomeZone is a control of the first run's Welcome dialog.
type welcomeZone struct {
	// index is the control's place in the dialog's focus order.
	index int
}

// The controls of the Welcome dialog take clicks.
var _ clicker = welcomeZone{index: 0}

// click focuses the control of the Welcome dialog, and presses it when it is not a folder, as
// enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func (z welcomeZone) click(model *Model) tea.Cmd {
	if model.view.welcome == nil {
		return nil
	}

	return model.welcomeAct(model.view.welcome.click(z.index))
}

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
	case dialog.BoxZone:
		return true
	case dialog.ControlZone, themeEditorZone:
		return vw.dialog != nil
	case welcomeZone:
		return vw.dialog == nil
	default:
		return false
	}
}

// dialogClick hands a click to the open flow dialog when it hit one of the dialog's controls,
// which focuses the control, and presses it when it is a button, as enter does.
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
