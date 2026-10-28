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
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
)

// TestHandshake covers the server refusing a connection that skips hello, sends an invalid
// message, or speaks another protocol version, such as version 1 without the config methods,
// version 2 without the source, radio and library methods, or version 3 without the podcast
// methods, and accepting one that greets with version 5.
func TestHandshake(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			name:  "hello",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`},
			want:  []string{`{"jsonrpc":"2.0","result":{"proto":13,"hostsTerminals":false},"id":1}`},
		},
		{
			name: "no hello",
			lines: []string{
				`{"jsonrpc":"2.0","id":1,"method":"next"}`,
				`{"jsonrpc":"2.0","id":2,"method":"hello","params":{"proto":13}}`,
			},
			want: []string{`{"error":{"message":"expected hello","code":2},"jsonrpc":"2.0","id":1}`},
		},
		{
			name:  "version 1",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":1}}`},
			want: []string{
				`{"error":{"message":"protocol 1 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 2",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":2}}`},
			want: []string{
				`{"error":{"message":"protocol 2 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 3",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":3}}`},
			want: []string{
				`{"error":{"message":"protocol 3 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 4",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":4}}`},
			want: []string{
				`{"error":{"message":"protocol 4 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 5",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":5}}`},
			want: []string{
				`{"error":{"message":"protocol 5 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 6",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":6}}`},
			want: []string{
				`{"error":{"message":"protocol 6 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 7",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":7}}`},
			want: []string{
				`{"error":{"message":"protocol 7 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 8",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":8}}`},
			want: []string{
				`{"error":{"message":"protocol 8 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 11",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`},
			want: []string{
				`{"error":{"message":"protocol 11 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "version 12",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":12}}`},
			want: []string{
				`{"error":{"message":"protocol 12 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "other version",
			lines: []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":14}}`},
			want: []string{
				`{"error":{"message":"protocol 14 not supported, this gofi speaks 13","code":2},"jsonrpc":"2.0","id":1}`,
			},
		},
		{
			name:  "not json",
			lines: []string{`hello`, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`},
			want:  []string{`{"error":{"message":"invalid message","code":-32700},"jsonrpc":"2.0","id":0}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			conn := serveMocks(t)
			assert.Equal(t, tt.want, exchange(t, conn, tt.lines...))
		})
	}
}

// TestRequestErrors covers an unknown method and params of the wrong shape getting error
// responses without closing the connection.
func TestRequestErrors(t *testing.T) {
	t.Parallel()

	conn := serveMocks(t)

	got := exchange(t, conn,
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`,
		`{"jsonrpc":"2.0","id":2,"method":"dance"}`,
		`{"jsonrpc":"2.0","id":3,"method":"seek","params":{"positionMs":"soon"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"repeat","params":{"mode":"twice"}}`,
	)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":13,"hostsTerminals":false},"id":1}`,
		`{"error":{"message":"unknown method dance","code":-32601},"jsonrpc":"2.0","id":2}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":3}`,
		`{"error":{"message":"unknown repeat mode: \"twice\"","code":-32602},"jsonrpc":"2.0","id":4}`,
	}, got)
}

// TestServeOverSocket covers a client reaching the server through a real socket, and canceling
// the server closing the listener and removing the socket.
func TestServeOverSocket(t *testing.T) {
	t.Parallel()

	path := socketPath(t)
	ctrl := mocks.NewMockController(t)
	ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var (
		wg       sync.WaitGroup
		serveErr error
	)

	srv := NewServer(&ServerOptions{
		Ctrl: ctrl, Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	wg.Go(func() { serveErr = srv.Serve(ctx, ln) })

	client, err := Dial(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, client.Next(t.Context()))
	require.NoError(t, client.Close())

	cancel()
	wg.Wait()
	require.NoError(t, serveErr)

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
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})
	err = srv.Serve(t.Context(), ln)
	require.ErrorIs(t, err, net.ErrClosed)
}

// TestServeConnectionLimit covers a client that opens more connections than the server serves at
// once: the one past the limit is closed as it comes, and a connection is served again once
// others close.
func TestServeConnectionLimit(t *testing.T) {
	t.Parallel()

	path := socketPath(t)

	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t),
		Keeper: mocks.NewMockKeeper(t), Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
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

// TestIdleConnectionCloses covers the server closing a connection whose client goes quiet.
func TestIdleConnectionCloses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		conn := serveMocks(t)

		time.Sleep(idleTimeout + time.Second)

		_, err := conn.Write([]byte("{}\n"))
		assert.Error(t, err, "the server hung up")
	})
}

// socketPath returns a socket path short enough for every OS, in a directory removed when the
// test ends.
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
