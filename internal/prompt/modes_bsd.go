// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix && !linux

package prompt

import "golang.org/x/sys/unix"

// Requests for a terminal's modes on macOS and the BSDs.
const (
	// getModes reads the modes.
	getModes = unix.TIOCGETA
	// setModes sets the modes at once.
	setModes = unix.TIOCSETA
	// dropInput sets the modes and drops the input not read yet.
	dropInput = unix.TIOCSETAF
)
