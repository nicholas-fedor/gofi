// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDialNotRunning covers dialing these paths:
//   - a path where nothing listens.
//   - a socket left behind by an instance that is gone.
//   - a path too long to connect to, where nothing can listen either.
func TestDialNotRunning(t *testing.T) {
	t.Parallel()

	_, err := Dial(t.Context(), socketPath(t))
	require.ErrorIs(t, err, ErrNotRunning, "no socket")

	_, err = Dial(t.Context(), filepath.Join(filepath.Dir(socketPath(t)), "d", "s"))
	require.ErrorIs(t, err, ErrNotRunning, "no directory")

	path := socketPath(t)

	var config net.ListenConfig

	stale, err := config.Listen(t.Context(), "unix", path)
	require.NoError(t, err)

	unix, ok := stale.(*net.UnixListener)
	require.True(t, ok)
	unix.SetUnlinkOnClose(false)
	require.NoError(t, stale.Close())

	_, err = Dial(t.Context(), path)
	require.ErrorIs(t, err, ErrNotRunning, "stale socket")

	_, err = Dial(t.Context(), "/"+strings.Repeat("s", maxSocketPath))
	require.ErrorIs(t, err, errPathTooLong)
	require.ErrorIs(t, err, ErrNotRunning)
}

// TestDialRefused covers a server that refuses the hello, which gives the client the protocol
// error.
func TestDialRefused(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()

	go answerOnce(server, `{"error":{"message":"expected hello","code":2},"jsonrpc":"2.0","id":1}`)

	_, err := greet(t.Context(), conn)
	rpcErr, ok := errors.AsType[*Error](err)
	require.True(t, ok)
	assert.Equal(t, codeProtocol, rpcErr.Code)
}

// TestGreetHangup covers a hello to a server that hung up on the connection before the hello.
//
// The send fails, which matches [ErrClosed] as any other hang-up does. It does not match
// [ErrNotRunning], since a gofi with too many connections hangs up too and still plays.
func TestGreetHangup(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("whether a send to a closed AF_UNIX peer fails at once on Windows is unverified, " +
			"so TestHungUp covers its Winsock codes")
	}

	path := socketPath(t)

	var config net.ListenConfig

	ln, err := config.Listen(t.Context(), "unix", path)
	require.NoError(t, err)

	t.Cleanup(func() { _ = ln.Close() })

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)

	server, err := ln.Accept()
	require.NoError(t, err)
	require.NoError(t, server.Close())

	_, err = greet(t.Context(), conn)
	require.ErrorIs(t, err, ErrClosed)
	require.NotErrorIs(t, err, ErrNotRunning)
}

// TestDialUnanswered covers a hello that ends on the caller's side, while a gofi that starts has
// bound its socket and does not answer yet. That gofi did not hang up, so neither a canceled dial
// nor one that ran out of time reports that it did.
func TestDialUnanswered(t *testing.T) {
	t.Parallel()

	path := socketPath(t)
	log := zerolog.Nop()

	sock := Bind(t.Context(), path, &log)
	t.Cleanup(sock.Close)

	timed, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()

	_, err := Dial(timed, path)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ErrClosed)

	canceled, cancel := context.WithCancel(t.Context())

	time.AfterFunc(50*time.Millisecond, cancel)

	_, err = Dial(canceled, path)
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, ErrClosed)
}

// TestCallAfterHangup covers a call failing when the server reads the request and closes the
// connection without answering.
func TestCallAfterHangup(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()

	go func() {
		defer func() { _ = server.Close() }()

		requests := bufio.NewScanner(server)
		if requests.Scan() {
			_, _ = server.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":false},"id":1}` + "\n"))
		}

		requests.Scan()
	}()

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	_, err = Call(t.Context(), client, pingMethod, None{})
	require.ErrorIs(t, err, ErrClosed)
}

// TestCallCanceled covers canceling a call that the server never answers, and a call made with a
// canceled context failing at once.
func TestCallCanceled(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		defer func() { _ = server.Close() }()

		requests := bufio.NewScanner(server)
		if requests.Scan() {
			_, _ = server.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":false},"id":1}` + "\n"))
		}

		// Cancel once the call is in flight, and never answer it.
		if requests.Scan() {
			cancel()
		}

		for requests.Scan() {
		}
	}()

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	_, err = Call(ctx, client, pingMethod, None{})
	require.ErrorIs(t, err, context.Canceled)

	_, err = Call(ctx, client, pingMethod, None{})
	require.ErrorIs(t, err, context.Canceled)
}

// TestReplyTo covers which responses answer a request.
//
// A response with the request's ID does, with a result or an error. The server's answer to a
// message it could not parse does too, with the ID 0. A response with another ID does not, whether
// it has a result or an error.
func TestReplyTo(t *testing.T) {
	t.Parallel()

	failed := &Error{Message: "boom", Code: codeFailed}
	unparsed := &Error{Message: "invalid message", Code: codeParse}

	// tests lists each response with whether it answers request 7.
	tests := []struct {
		// in is the response.
		in incoming
		// name names the case.
		name string
		// answers reports whether it answers the request.
		answers bool
	}{
		{name: "result", in: incoming{Error: nil, Method: "", Result: []byte(`1`), Params: nil, ID: 7}, answers: true},
		{name: "error", in: incoming{Error: failed, Method: "", Result: nil, Params: nil, ID: 7}, answers: true},
		{name: "parse error", in: incoming{Error: unparsed, Method: "", Result: nil, Params: nil, ID: 0}, answers: true},
		{name: "other result", in: incoming{Error: nil, Method: "", Result: []byte(`1`), Params: nil, ID: 6}},
		{name: "other error", in: incoming{Error: failed, Method: "", Result: nil, Params: nil, ID: 6}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := request{JSONRPC: jsonrpcVersion, Method: "ping", Params: nil, ID: 7}

			resp, err := replyTo(&req, &tt.in)
			if !tt.answers {
				require.ErrorIs(t, err, errMismatch)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.in.Error, resp.Error)
		})
	}
}

// serveQuit runs a server for one in-memory connection until the test ends, and returns a greeted
// client of it. The server's quit is quit, which is nil for a gofi that runs its own TUI.
//
// Parameters:
//   - t: the test.
//   - quit: quits gofi, or nil for a gofi that runs its own TUI.
//
// Returns:
//   - *Client: the client.
func serveQuit(t *testing.T, quit func()) *Client {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	server, conn := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Takeover: nil, Quit: quit, Log: &log,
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
	assert.Equal(t, codeFailed, refused.Code)
	assert.Equal(t, ownTUIMessage, refused.Message)
}
