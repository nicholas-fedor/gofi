// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package attach

import (
	"net"
	"os"
)

// CanAttach reports whether a terminal can open the TUI of gofi serve here, which passes the
// terminal's descriptors over the socket, as only Unix systems can. Here gofi serve runs without a
// TUI, and the gofi commands control it.
//
// Returns:
//   - bool: false.
func CanAttach() bool {
	return false
}

// sendTerminal fails, since only Unix systems pass descriptors over a socket.
//
// Returns:
//   - error: always the failure of an attach without a terminal.
func sendTerminal(*net.UnixConn, *os.File, *os.File) error {
	return errNoTerminal
}

// receiveTerminal fails, since only Unix systems pass descriptors over a socket.
//
// Returns:
//   - in: always nil.
//   - out: always nil.
//   - error: always the failure of an attach without a terminal.
//
//nolint:nonamedreturns // Same-type returns need names.
func receiveTerminal(*net.UnixConn) (in, out *os.File, err error) {
	return nil, nil, errNoTerminal
}
