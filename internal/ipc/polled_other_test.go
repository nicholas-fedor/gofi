// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package ipc

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPolled covers a connection that is used as it is, and telling a Unix socket from a pipe.
func TestPolled(t *testing.T) {
	t.Parallel()

	socket := new(net.UnixConn)
	assert.Same(t, socket, polled(socket))

	unix, ok := unixOf(socket)
	assert.True(t, ok)
	assert.Same(t, socket, unix)

	pipe, _ := net.Pipe()

	_, ok = unixOf(pipe)
	assert.False(t, ok, "a pipe is no Unix socket")
}
