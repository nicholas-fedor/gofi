// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux || darwin

package ipc

import (
	"fmt"
	"net"
	"os"
	"syscall"
)

// checkPeer refuses a socket connection with another user at its other end: a client the server
// accepted, or the server a client reached. Connections that are not sockets, such as
// in-process pipes, are allowed.
//
// Parameters:
//   - conn: the accepted or dialed connection.
//
// Returns:
//   - error: [ErrForeignPeer] for another user, or the credential lookup failure.
func checkPeer(conn net.Conn) error {
	raw, ok := conn.(syscall.Conn)
	if !ok {
		return nil
	}

	control, err := raw.SyscallConn()
	if err != nil {
		return fmt.Errorf("read peer credentials: %w", err)
	}

	var (
		uid    uint32
		uidErr error
	)

	err = control.Control(func(fd uintptr) {
		uid, uidErr = peerUID(fd)
	})
	if err != nil {
		return fmt.Errorf("read peer credentials: %w", err)
	}

	if uidErr != nil {
		return uidErr
	}

	if int(uid) != os.Getuid() {
		return fmt.Errorf("%w: uid %d", ErrForeignPeer, uid)
	}

	return nil
}
