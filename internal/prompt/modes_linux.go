// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package prompt

import "golang.org/x/sys/unix"

// Requests for a terminal's modes on Linux.
const (
	// getModes reads the modes.
	getModes = unix.TCGETS
	// setModes sets the modes at once.
	setModes = unix.TCSETS
)

// dropInput sets the modes and drops the input not read yet.
//
// The call waits for the output to be sent first, which a pseudo-terminal does at once.
//
// Parameters:
//   - fd: the terminal.
//   - modes: the modes.
//
// Returns:
//   - error: the failure to set the modes.
func dropInput(fd int, modes *unix.Termios) error {
	return unix.IoctlSetTermios(fd, unix.TCSETSF, modes) //nolint:wrapcheck // The caller drops the failure.
}
