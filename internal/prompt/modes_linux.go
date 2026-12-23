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
	// dropInput sets the modes and drops the input not read yet.
	dropInput = unix.TCSETSF
)
