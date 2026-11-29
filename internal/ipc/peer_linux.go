// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"fmt"
	"syscall"
)

// peerUID reads the user at the other end of a socket from its SO_PEERCRED credentials.
//
// Parameters:
//   - fd: the socket's descriptor.
//
// Returns:
//   - uint32: the user's ID.
//   - error: the credential lookup failure.
func peerUID(fd uintptr) (uint32, error) {
	cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer credentials: %w", err)
	}

	return cred.Uid, nil
}
