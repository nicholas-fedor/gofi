// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package ipc

import (
	"net"
)

// polled returns conn as it is, since only Windows can lose the peer's hang-up.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - [net.Conn]: conn.
func polled(conn net.Conn) net.Conn {
	return conn
}

// unixOf returns a connection as a Unix socket.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - *[net.UnixConn]: the Unix socket.
//   - bool: whether conn is one.
func unixOf(conn net.Conn) (*net.UnixConn, bool) {
	unix, ok := conn.(*net.UnixConn)

	return unix, ok
}
