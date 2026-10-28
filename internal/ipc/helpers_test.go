// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
)

// errRefused is the error the mock controller returns to test error handling.
var errRefused = errors.New("refused")

// serveOnPipe runs a server for one in-memory connection and returns the client end, with a mock
// keeper that expects no call. The server stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - ctrl: the controller the server drives.
//   - items: the resolver the server uses.
//   - cfg: the settings the server reads and changes.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveOnPipe(t *testing.T, ctrl Controller, items Resolver, cfg Configurer) net.Conn {
	t.Helper()

	return serveKeeperOnPipe(t, ctrl, items, cfg, mocks.NewMockKeeper(t))
}

// serveKeeperOnPipe runs a server for one in-memory connection and returns the client end. The
// server stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - ctrl: the controller the server drives.
//   - items: the resolver the server uses.
//   - cfg: the settings the server reads and changes.
//   - keeper: changes the sources in search, the stations and the index.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveKeeperOnPipe(t *testing.T, ctrl Controller, items Resolver, cfg Configurer, keeper Keeper) net.Conn {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: ctrl, Items: items, Settings: cfg, Keeper: keeper,
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		wg.Wait()
	})

	return client
}

// serveMocks runs a server over mocks of the controller, the resolver and the settings for one
// in-memory connection, for tests that expect the server to call none of them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveMocks(t *testing.T) net.Conn {
	t.Helper()

	return serveOnPipe(t, mocks.NewMockController(t), mocks.NewMockResolver(t), mocks.NewMockConfigurer(t))
}

// newPipeClient returns a client talking to a server over an in-memory connection, with mocks
// for the controller and the resolver.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the greeted client.
//   - *mocks.MockController: the controller mock.
//   - *mocks.MockResolver: the resolver mock.
func newPipeClient(t *testing.T) (*Client, *mocks.MockController, *mocks.MockResolver) {
	t.Helper()

	ctrl, items := mocks.NewMockController(t), mocks.NewMockResolver(t)

	client, err := greet(t.Context(), serveOnPipe(t, ctrl, items, mocks.NewMockConfigurer(t)))
	require.NoError(t, err)

	return client, ctrl, items
}

// exchange writes raw lines to conn and returns the line the server answers each with.
//
// Parameters:
//   - t: the test.
//   - conn: the client end of a connection.
//   - lines: the raw messages, without newlines.
//
// Returns:
//   - []string: the responses, one per message, until the server hangs up.
func exchange(t *testing.T, conn net.Conn, lines ...string) []string {
	t.Helper()

	reader := bufio.NewScanner(conn)

	var replies []string

	for _, line := range lines {
		_, err := conn.Write([]byte(line + "\n"))
		if err != nil {
			break
		}

		if !reader.Scan() {
			break
		}

		replies = append(replies, reader.Text())
	}

	return replies
}

// answerOnce plays a server that reads one request, writes reply and hangs up.
//
// Parameters:
//   - conn: the server end of a connection.
//   - reply: the raw response, without a newline.
func answerOnce(conn net.Conn, reply string) {
	defer func() { _ = conn.Close() }()

	if bufio.NewScanner(conn).Scan() {
		_, _ = conn.Write([]byte(reply + "\n"))
	}
}

// newKeeperClient returns a client talking to a server over an in-memory connection, with a mock
// keeper for the source, radio and library methods.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the greeted client.
//   - *mocks.MockKeeper: the keeper mock.
func newKeeperClient(t *testing.T) (*Client, *mocks.MockKeeper) {
	t.Helper()

	keeper := mocks.NewMockKeeper(t)
	conn := serveKeeperOnPipe(t, mocks.NewMockController(t), mocks.NewMockResolver(t), mocks.NewMockConfigurer(t),
		keeper)

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	return client, keeper
}

// greetOnly plays a server that answers the hello, then writes each of replies once a request
// arrives, and hangs up after the last.
//
// Parameters:
//   - conn: the server end of a connection.
//   - replies: the raw messages to write after the first request, without newlines.
func greetOnly(conn net.Conn, replies ...string) {
	defer func() { _ = conn.Close() }()

	requests := bufio.NewScanner(conn)
	if !requests.Scan() {
		return
	}

	_, _ = conn.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":13,"hostsTerminals":false},"id":1}` + "\n"))

	if !requests.Scan() {
		return
	}

	for _, reply := range replies {
		_, _ = conn.Write([]byte(reply + "\n"))
	}
}
