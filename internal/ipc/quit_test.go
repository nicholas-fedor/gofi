// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"net"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveQuit runs a server for one in-memory connection and returns a greeted client of it. The
// server's quit is quit, which is nil for a gofi that runs its own TUI. The server stops when
// the test ends.
func serveQuit(t *testing.T, quit func()) *Client {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	server, conn := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Attacher: nil, Quit: quit, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestQuit covers a quit of gofi serve, which answers and then stops. It also covers a quit of a
// gofi that runs its own TUI, which refuses it.
func TestQuit(t *testing.T) {
	t.Parallel()

	stopped := make(chan struct{})
	client := serveQuit(t, func() { close(stopped) })

	require.NoError(t, client.Quit(t.Context()))
	<-stopped

	err := serveQuit(t, nil).Quit(t.Context())

	var refused *Error

	require.ErrorAs(t, err, &refused, "%v", err)
	assert.Equal(t, CodeFailed, refused.Code)
	assert.Equal(t, ownTUIMessage, refused.Message)
}
