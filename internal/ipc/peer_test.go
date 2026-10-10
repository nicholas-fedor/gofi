// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCheckPeer covers a socket connection with the same user at either end and an in-process
// pipe both being allowed.
func TestCheckPeer(t *testing.T) {
	t.Parallel()

	ln, err := Listen(t.Context(), socketPath(t))
	require.NoError(t, err)

	t.Cleanup(func() { _ = ln.Close() })

	accepted := make(chan net.Conn, 1)

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr == nil {
			accepted <- conn
		}

		close(accepted)
	}()

	var dialer net.Dialer

	client, err := dialer.DialContext(t.Context(), "unix", ln.Addr().String())
	require.NoError(t, err)

	t.Cleanup(func() { _ = client.Close() })

	server := <-accepted
	require.NotNil(t, server)

	t.Cleanup(func() { _ = server.Close() })

	require.NoError(t, checkPeer(server), "the server allows a client of the same user")
	require.NoError(t, checkPeer(client), "the client allows a server of the same user")

	pipe, other := net.Pipe()
	t.Cleanup(func() { _, _ = pipe.Close(), other.Close() })

	assert.NoError(t, checkPeer(pipe), "a pipe has no peer to check")
}
