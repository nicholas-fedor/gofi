// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package ipc

import (
	"net"
	"os"
)

// sendTerminal fails, since only Unix systems pass descriptors over a socket.
//
// Returns:
//   - error: always [errNoTerminal].
func sendTerminal(*net.UnixConn, *os.File, *os.File) error {
	return errNoTerminal
}

// receiveTerminal fails, since only Unix systems pass descriptors over a socket.
//
// Returns:
//   - *os.File: always nil.
//   - *os.File: always nil.
//   - error: always [errNoTerminal].
func receiveTerminal(*net.UnixConn) (*os.File, *os.File, error) {
	return nil, nil, errNoTerminal
}
