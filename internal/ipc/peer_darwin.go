// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// peerUID reads the user at the other end of a socket from its LOCAL_PEERCRED credentials.
//
// Parameters:
//   - fd: the socket's descriptor.
//
// Returns:
//   - uint32: the user's ID.
//   - error: the credential lookup failure.
func peerUID(fd uintptr) (uint32, error) {
	cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer credentials: %w", err)
	}

	return cred.Uid, nil
}
