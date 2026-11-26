// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
)

// Init returns the command the TUI starts with, as the program asks for it before the first
// message, without running it.
//
// A test reads from it whether the TUI asks the terminal for anything as it starts, such as its
// background.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func (r *Rig) Init() tea.Cmd {
	return r.model.Init()
}

// Reattach makes the TUI ready for another terminal, as gofi serve does when a terminal attaches
// to a TUI that opens as it was left.
//
// The TUI forgets the covers, the clicks and the last key of the terminal before.
func (r *Rig) Reattach() {
	r.model.Reattach()
}

// Screen returns the TUI's root model, for the screen's own tests, which read what it keeps
// between messages.
//
// Returns:
//   - *screen.Model: the model.
func (r *Rig) Screen() *screen.Model {
	return r.model.Model
}

// Canvas draws the frame anew on a canvas, as the TUI shows it when no update kept a frame.
//
// A test reads the style of a cell from it. A test also compares its rows, rendered with their
// escape sequences, with the frame the TUI shows.
//
// Returns:
//   - *canvas.Canvas: the frame.
func (r *Rig) Canvas() *canvas.Canvas {
	return r.model.Frame()
}
