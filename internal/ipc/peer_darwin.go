// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"fmt"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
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
		cred    *unix.Xucred
		credErr error
	)

	err = control.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	})
	if err != nil {
		return fmt.Errorf("read peer credentials: %w", err)
	}

	if credErr != nil {
		return fmt.Errorf("read peer credentials: %w", credErr)
	}

	if int(cred.Uid) != os.Getuid() {
		return fmt.Errorf("%w: uid %d", ErrForeignPeer, cred.Uid)
	}

	return nil
}
