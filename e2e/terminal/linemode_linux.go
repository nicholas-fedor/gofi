// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e && linux

package terminal

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// lineMode names how the pseudo-terminal's line discipline takes input, read through its
// controlling side, which reports the settings of gofi's side:
//   - "raw": no line editing, such as while the TUI reads every key itself.
//   - "echo": line editing with echo, such as after the TUI hands the terminal over and before a
//     prompt reads it.
//   - "no echo": line editing without echo, such as while a passphrase prompt reads.
//
// Parameters:
//   - pty: the controlling side of the pseudo-terminal.
//
// Returns:
//   - string: the mode, or why it could not be read.
func lineMode(pty *os.File) string {
	termios, err := unix.IoctlGetTermios(int(pty.Fd()), unix.TCGETS)

	switch {
	case err != nil:
		return fmt.Sprintf("unknown (%v)", err)
	case termios.Lflag&unix.ICANON == 0:
		return "raw"
	case termios.Lflag&unix.ECHO != 0:
		return "echo"
	default:
		return "no echo"
	}
}
