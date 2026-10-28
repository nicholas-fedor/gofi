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
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Test doubles of the protocol.
var (
	// errRefused is the error the mocks return to test error handling.
	errRefused = errors.New("refused")
	// pingMethod is a method the tests call, which takes and gives nothing.
	pingMethod = Method[None, None]{Name: "ping"}
)

// serveOnPipe runs a server for one in-memory connection and returns the client end, with a mock
// controller and a mock keeper that expect no call. The server stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - cfg: the settings the server reads and changes.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveOnPipe(t *testing.T, cfg Configurer) net.Conn {
	t.Helper()

	return serveKeeperOnPipe(t, cfg, mocks.NewMockKeeper(t))
}

// serveKeeperOnPipe runs a server for one in-memory connection and returns the client end. The
// server stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - cfg: the settings the server reads and changes.
//   - keeper: changes the sources in search, the stations and the index.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveKeeperOnPipe(t *testing.T, cfg Configurer, keeper Keeper) net.Conn {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Player: nil, Settings: cfg, Keeper: keeper,
		Podcasts: nil, Favorites: nil, History: nil, Log: &log,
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

// serveMocks runs a server over mocks of the controller and the settings for one in-memory
// connection, for tests that expect the server to call neither.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveMocks(t *testing.T) net.Conn {
	t.Helper()

	return serveOnPipe(t, mocks.NewMockConfigurer(t))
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
	conn := serveKeeperOnPipe(t, mocks.NewMockConfigurer(t), keeper)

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

// queued returns a state whose queue holds the songs titled by names, in play order, with the
// one at current playing.
//
// Parameters:
//   - current: the index of the current entry, or -1 for none.
//   - names: the titles.
//
// Returns:
//   - playback.State: the state.
func queued(current int, names ...string) playback.State {
	st := playback.State{Status: playback.StatusPlaying}

	for i, name := range names {
		st.Queue = append(st.Queue, playback.Entry{
			Item: playback.Item{Source: "subsonic:3", Ref: "tr-" + name, Title: name}, ID: uint64(10 - i),
		})
	}

	if current >= 0 {
		st.Current = st.Queue[current].ID
	}

	return st
}
