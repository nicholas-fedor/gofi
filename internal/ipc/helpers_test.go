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
)

// Test doubles of the protocol.
var (
	// errRefused is the error the mocks return to test error handling.
	errRefused = errors.New("refused")
	// pingMethod is a method the tests call, which takes and gives nothing.
	pingMethod = Method[None, None]{Name: "ping"}
)

// quietServer returns a server without a takeover, whose log is discarded.
//
// Parameters:
//   - quit: quits gofi, or nil for a gofi that runs its own TUI.
//
// Returns:
//   - *Server: the server.
func quietServer(quit func()) *Server {
	log := zerolog.Nop()

	return NewServer(&ServerOptions{Takeover: nil, Quit: quit, Log: &log})
}

// serveOnPipe runs a server for one in-memory connection until the test ends, and returns the
// client end.
//
// Parameters:
//   - t: the test.
//   - srv: the server.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveOnPipe(t *testing.T, srv *Server) net.Conn {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server, srv.hello) })

	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		wg.Wait()
	})

	return client
}

// exchange writes raw lines to a connection and returns the line the server sends back for each.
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

// answerOnce plays a server that reads one request, writes reply, and hangs up.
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

// greetOnly plays a server that responds to the hello. Once the next request arrives, it writes
// each of the replies passed in and hangs up after the last.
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

	_, _ = conn.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":false},"id":1}` + "\n"))

	if !requests.Scan() {
		return
	}

	for _, reply := range replies {
		_, _ = conn.Write([]byte(reply + "\n"))
	}
}
