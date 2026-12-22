// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHandshake covers the server refusing a connection that:
//   - skips hello.
//   - sends an invalid message.
//   - speaks another protocol version, such as version 1 without the config methods, version 2
//     without the source, radio, and library methods, or version 3 without the podcast methods.
//
// It also covers the server accepting a connection that greets with version 5.
func TestHandshake(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			name:  "hello",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":17}}`},
			want:  []string{`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":false},"id":1}`},
		},
		{
			name: "no hello",
			lines: []string{
				`{"jsonrpc":"2.0","id":1,"method":"next"}`,
				`{"jsonrpc":"2.0","id":2,"method":"hello","params":{"proto":17}}`,
			},
			want: []string{`{"error":{"message":"expected hello","code":2},"jsonrpc":"2.0","id":1}`},
		},
		{
			name:  "version 1",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":1}}`},
			want: []string{
				`{"error":{"message":"protocol 1 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 2",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":2}}`},
			want: []string{
				`{"error":{"message":"protocol 2 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 3",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":3}}`},
			want: []string{
				`{"error":{"message":"protocol 3 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 4",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":4}}`},
			want: []string{
				`{"error":{"message":"protocol 4 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 5",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":5}}`},
			want: []string{
				`{"error":{"message":"protocol 5 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 6",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":6}}`},
			want: []string{
				`{"error":{"message":"protocol 6 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 7",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":7}}`},
			want: []string{
				`{"error":{"message":"protocol 7 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 8",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":8}}`},
			want: []string{
				`{"error":{"message":"protocol 8 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 11",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`},
			want: []string{
				`{"error":{"message":"protocol 11 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 12",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":12}}`},
			want: []string{
				`{"error":{"message":"protocol 12 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 13",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`},
			want: []string{
				`{"error":{"message":"protocol 13 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 14",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":14}}`},
			want: []string{
				`{"error":{"message":"protocol 14 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 15",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":15}}`},
			want: []string{
				`{"error":{"message":"protocol 15 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 16",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":16}}`},
			want: []string{
				`{"error":{"message":"protocol 16 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "other version",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":18}}`},
			want: []string{
				`{"error":{"message":"protocol 18 not supported, this gofi speaks 17","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "not json",
			lines: []string{`hello`, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":15}}`},
			want:  []string{`{"error":{"message":"invalid message","code":-32700},"jsonrpc":"2.0","id":0}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			conn := serveOnPipe(t)
			assert.Equal(t, tt.want, exchange(t, conn, tt.lines...))
		})
	}
}

// TestServeOverSocket covers a client calling a method the server registered through a real socket,
// and canceling the server closing the listener and removing the socket.
func TestServeOverSocket(t *testing.T) {
	t.Parallel()

	path := socketPath(t)
	pinged := 0

	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var (
		wg       sync.WaitGroup
		serveErr error
	)

	srv := NewServer(&ServerOptions{
		Log: &log,
	})
	Register(srv, pingMethod, func(context.Context, None) (None, error) {
		pinged++

		return None{}, nil
	})

	wg.Go(func() { serveErr = srv.Serve(ctx, ln) })

	client, err := Dial(t.Context(), path)
	require.NoError(t, err)

	_, err = Call(t.Context(), client, pingMethod, None{})
	require.NoError(t, err)
	require.NoError(t, client.Close())

	cancel()
	wg.Wait()
	require.NoError(t, serveErr)
	assert.Equal(t, 1, pinged)

	_, err = os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "closing the listener removes the socket")
}

// TestServeAcceptFailure covers Serve reporting a listener that fails while the server runs.
func TestServeAcceptFailure(t *testing.T) {
	t.Parallel()

	ln, err := Listen(t.Context(), socketPath(t))
	require.NoError(t, err)
	require.NoError(t, ln.Close())

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Log: &log,
	})
	err = srv.Serve(t.Context(), ln)
	require.ErrorIs(t, err, net.ErrClosed)
}

// stoppingListener is a listener whose Accept stops the server before it hands over a connection.
type stoppingListener struct {
	net.Listener

	// stop cancels the server's context.
	stop context.CancelFunc
	// conn is the connection Accept hands over once.
	conn net.Conn
	// closed reports whether the server closed the listener.
	closed atomic.Bool
}

// Accept stops the server, hands over the connection the first time, and fails after that.
//
// Returns:
//   - net.Conn: the connection.
//   - error: the failure of every call after the first.
func (l *stoppingListener) Accept() (net.Conn, error) {
	l.stop()

	conn := l.conn
	if conn == nil {
		return nil, net.ErrClosed
	}

	l.conn = nil

	return conn, nil
}

// Close records that the server closed the listener.
//
// Returns:
//   - error: always nil.
func (l *stoppingListener) Close() error {
	l.closed.Store(true)

	return nil
}

// TestServeAfterStop covers a server that accepts a connection after its context ended. It closes
// the connection unanswered and returns with its listener closed, so no later client connects to a
// socket nobody serves.
func TestServeAfterStop(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{Takeover: nil, Quit: nil, Log: &log})

	ln := &stoppingListener{Listener: nil, stop: cancel, conn: server}

	require.NoError(t, srv.Serve(ctx, ln))
	assert.True(t, ln.closed.Load(), "the server closed its listener before it returned")

	_, err := client.Write([]byte("{}\n"))
	assert.ErrorIs(t, err, io.ErrClosedPipe, "the server closed the connection")
}

// TestServeConnAfterStop covers a connection whose context ended before its first message. The
// server answers nothing, not even the hello.
func TestServeConnAfterStop(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	server, client := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{Takeover: nil, Quit: nil, Log: &log})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	// The write fails once the server has closed its end, which it may do before the hello is
	// written.
	_, _ = client.Write([]byte(`{"jsonrpc":"2.0","id":0,"method":"hello","params":{"version":1}}` + "\n"))

	_, err := client.Read(make([]byte, 1))
	require.Error(t, err, "no answer comes")

	wg.Wait()
}

// TestServeConnectionLimit covers a client that opens more connections than the server serves at
// once, which closes the one past the limit as it comes and serves a connection again once others
// close.
func TestServeConnectionLimit(t *testing.T) {
	t.Parallel()

	path := socketPath(t)

	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })
	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	var dialer net.Dialer

	held := make([]net.Conn, 0, maxConns)

	for range maxConns {
		conn, dialErr := dialer.DialContext(t.Context(), "unix", path)
		require.NoError(t, dialErr)

		held = append(held, conn)
	}

	past, err := dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)
	require.NoError(t, past.SetReadDeadline(time.Now().Add(5*time.Second)))

	_, err = past.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF, "the server closed the connection past the limit")
	require.NoError(t, past.Close())

	for _, conn := range held {
		require.NoError(t, conn.Close())
	}

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		client, dialErr := Dial(t.Context(), path)
		if assert.NoError(c, dialErr) {
			_ = client.Close()
		}
	}, 5*time.Second, 10*time.Millisecond)
}

// TestIdleConnectionCloses covers the server closing a connection whose client sends nothing for
// longer than the idle timeout.
func TestIdleConnectionCloses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		conn := serveOnPipe(t)

		time.Sleep(idleTimeout + time.Second)

		_, err := conn.Write([]byte("{}\n"))
		assert.Error(t, err, "the server hung up")
	})
}

// socketPath returns a socket path short enough for every OS, in a directory removed when the test
// ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the path.
func socketPath(t *testing.T) string {
	t.Helper()

	return filepath.Join(t.TempDir(), "s")
}
