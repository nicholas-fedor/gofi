// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// formZone is a control of the open flow dialog, such as a field or a button of Add Navidrome /
// Subsonic.
type formZone struct {
	// index is the control's place in the dialog's focus order.
	index int
}

// welcomeZone is a control of the first run's Welcome dialog.
type welcomeZone struct {
	// index is the control's place in the dialog's focus order.
	index int
}

// The controls of the flow dialogs and of the Welcome dialog take clicks.
var (
	_ clicker = formZone{index: 0}
	_ clicker = welcomeZone{index: 0}
)

// click focuses the control of the open flow dialog, and presses it when it is a button, as
// enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func (z formZone) click(model *Model) tea.Cmd {
	if model.view.dialog == nil {
		return nil
	}

	cmd, closed := model.view.dialog.Click(z.index)
	if closed {
		model.closeDialog()
	}

	return cmd
}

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
	case formZone, themeEditorZone:
		return vw.dialog != nil
	case welcomeZone:
		return vw.dialog == nil
	default:
		return false
	}
}
