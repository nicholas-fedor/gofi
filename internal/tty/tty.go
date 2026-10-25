// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tty

import "os"

// Terminal is the terminal of a gofi that attached to the one running in the background, which
// runs the TUI on it.
type Terminal struct {
	// In reads the terminal's keys.
	In *os.File
	// Out writes to the terminal.
	Out *os.File
	// Resized delivers the terminal's latest size each time it changes.
	Resized <-chan Size
	// Env is the attached gofi's environment, which tells what the terminal can draw.
	Env []string
	// Size is the terminal's size when it attached.
	Size Size
}

// Size is the size of a terminal in cells.
type Size struct {
	// Width is the number of columns.
	Width int `json:"width"`
	// Height is the number of rows.
	Height int `json:"height"`
}
