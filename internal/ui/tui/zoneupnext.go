// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// upNextPanelZone is an entry of the Up next panel of wide windows.
type upNextPanelZone struct {
	// id is the entry's ID in the queue.
	id uint64
	// rows is how many entries the panel shows, which bounds how far the wheel scrolls it.
	rows int
}

// The Up next panel's entries play on a double-click, as the Queue view's rows do, and scroll
// with the wheel. The list has no cursor for a single click to move.
var (
	_ opener   = upNextPanelZone{id: 0, rows: 0}
	_ scroller = upNextPanelZone{id: 0, rows: 0}
)

// open plays the entry, as enter does on it in the Queue view.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the jump command.
func (z upNextPanelZone) open(model *Model) tea.Cmd {
	return model.jumpTo(z.id)
}

// scroll moves the panel's entries one row up or down.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (z upNextPanelZone) scroll(model *Model, key string) tea.Cmd {
	model.view.upNext.Scroll(&model.state, z.rows, key)

	return nil
}
