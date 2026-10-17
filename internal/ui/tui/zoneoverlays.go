// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// menuItemZone is an entry of the open source, sort or add source menu.
type menuItemZone struct {
	// index is the entry's place in the menu.
	index int
}

// menuBoxZone is the box of the open source, sort or add source menu, so a click on its border
// keeps the menu open.
type menuBoxZone struct{}

// toastZone is a toast, which a click dismisses.
type toastZone struct {
	// index is the toast's place in the stack, oldest first.
	index int
}

// The menus' and the toasts' zones take clicks, and the menus' lists take the wheel.
var (
	_ clicker  = menuItemZone{index: 0}
	_ scroller = menuItemZone{index: 0}
	_ scroller = menuBoxZone{}
	_ clicker  = toastZone{index: 0}
)

// menuItem returns the zone of a menu's entry, for the menus to mark their entries with.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's menuItemZone.
func menuItem(index int) any {
	return menuItemZone{index: index}
}

// toastTag returns the zone of a toast, for the stack to mark its toasts with.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - any: the toast's toastZone.
func toastTag(index int) any {
	return toastZone{index: index}
}

// click chooses the entry, as enter does with the cursor on it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of a newly chosen source or order, or nil.
func (z menuItemZone) click(model *Model) tea.Cmd {
	switch {
	case model.view.menu.open:
		model.view.menu.cursor = z.index

		return model.menuPress(keymap.Enter)
	case model.view.sort.open:
		model.view.sort.cursor = z.index

		return model.sortPress(keymap.Enter)
	case model.view.sources.MenuOpen():
		return model.openAddFlow(model.view.sources.PickKind(z.index))
	case model.view.addTo.open:
		model.view.addTo.cursor = z.index

		return model.addToPress(keymap.Enter)
	case model.view.browse.Picking():
		return model.view.browse.Pick(z.index)
	default:
		return nil
	}
}

// scroll moves the menu's cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (menuItemZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.menuKey(key)

	return cmd
}

// scroll moves the menu's cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (menuBoxZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.menuKey(key)

	return cmd
}

// click dismisses the toast.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z toastZone) click(model *Model) tea.Cmd {
	model.view.toasts.Dismiss(z.index)

	return nil
}
