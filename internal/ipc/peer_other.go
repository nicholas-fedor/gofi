// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux && !darwin

package ipc

import (
	"net"
)

// checkPeer allows every connection. On Windows the socket's directory in the user's profile
// is what keeps other users out.
//
// Parameters:
//   - _: the accepted connection.
//
// Returns:
//   - error: always nil.
func checkPeer(_ net.Conn) error {
	return nil
}
