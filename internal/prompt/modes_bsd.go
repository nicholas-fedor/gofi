// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix && !linux

package prompt

import (
	"errors"

	"golang.org/x/sys/unix"
)

// Requests for a terminal's modes on macOS and the BSDs.
const (
	// getModes reads the modes.
	getModes = unix.TIOCGETA
	// setModes sets the modes at once.
	setModes = unix.TIOCSETA
)

// dropInput sets the modes and drops the input not read yet.
//
// It takes two calls. The one call for both waits until the terminal has shown all output, which a terminal
// that hangs never does.
//
// Parameters:
//   - fd: the terminal.
//   - modes: the modes.
//
// Returns:
//   - error: the failure to drop the input or to set the modes.
func dropInput(fd int, modes *unix.Termios) error {
	return errors.Join(
		unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH), unix.IoctlSetTermios(fd, setModes, modes),
	)
}
