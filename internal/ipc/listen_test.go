// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestListen covers these cases:
//   - binding a fresh path with owner-only permissions.
//   - replacing a stale socket.
//   - refusing a path that holds another file or is too long to bind.
func TestListen(t *testing.T) {
	t.Parallel()

	t.Run("fresh", func(t *testing.T) {
		t.Parallel()

		path := socketPath(t)

		ln, err := Listen(t.Context(), path)
		require.NoError(t, err)

		t.Cleanup(func() { _ = ln.Close() })

		info, err := os.Stat(path)
		require.NoError(t, err)
		dirstest.AssertMode(t, socketMode, info)
	})

	t.Run("stale socket", func(t *testing.T) {
		t.Parallel()

		path := socketPath(t)

		// A listener that does not unlink on close leaves its socket behind.
		var config net.ListenConfig

		stale, err := config.Listen(t.Context(), "unix", path)
		require.NoError(t, err)

		unix, ok := stale.(*net.UnixListener)
		require.True(t, ok)
		unix.SetUnlinkOnClose(false)
		require.NoError(t, stale.Close())

		ln, err := Listen(t.Context(), path)
		require.NoError(t, err)
		require.NoError(t, ln.Close())
	})

	t.Run("not a socket", func(t *testing.T) {
		t.Parallel()

		path := socketPath(t)
		require.NoError(t, os.WriteFile(path, []byte("keep"), 0o600))

		_, err := Listen(t.Context(), path)
		require.ErrorIs(t, err, errNotSocket)

		kept, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "keep", string(kept), "the file is left alone")
	})

	t.Run("too long", func(t *testing.T) {
		t.Parallel()

		_, err := Listen(t.Context(), filepath.Join(t.TempDir(), strings.Repeat("s", maxSocketPath)))
		require.ErrorIs(t, err, errPathTooLong)
	})

	t.Run("missing directory", func(t *testing.T) {
		t.Parallel()

		_, err := Listen(t.Context(), filepath.Join(socketPath(t), "missing", "s"))
		require.Error(t, err)
	})
}

// TestBind covers binding a socket, which closing removes, and a socket that cannot be bound. It
// leaves remote control off with a warning and nothing to close.
func TestBind(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.sock")
	log := zerolog.Nop()

	sock := Bind(t.Context(), path, &log)
	require.NotNil(t, sock.ln)
	sock.Close()
	assert.NoFileExists(t, path)

	// A regular file where the socket goes is not replaced.
	blocked := filepath.Join(t.TempDir(), "file.sock")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	var out strings.Builder

	warned := zerolog.New(&out)

	off := Bind(t.Context(), blocked, &warned)
	assert.Nil(t, off.ln)
	assert.Contains(t, out.String(), "remote control is off")
	off.Close()
	off.Serve(t.Context(), nil)
}

// TestSocketCloseHangsUp covers a gofi that fails to start with a command waiting on its socket.
// Closing the socket ends the wait with [ErrNotRunning].
func TestSocketCloseHangsUp(t *testing.T) {
	t.Parallel()

	path := socketPath(t)
	log := zerolog.Nop()
	sock := Bind(t.Context(), path, &log)

	var dialer net.Dialer

	// The connection waits on the socket from here on, since connecting takes no accept.
	conn, err := dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)

	sock.Close()

	_, err = greet(t.Context(), polled(conn))
	require.ErrorIs(t, err, ErrNotRunning)
}

// TestSocketServe covers serving the socket until the context ends, which answers a command sent
// before the server ran. It also covers a socket that fails, which is logged.
func TestSocketServe(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Log: &log,
	})

	path := filepath.Join(t.TempDir(), "gofi.sock")
	sock := Bind(t.Context(), path, &log)
	ctx, cancel := context.WithCancel(t.Context())

	var (
		dialer net.Dialer
		wg     sync.WaitGroup
	)

	early, err := dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)

	wg.Go(func() { sock.Serve(ctx, srv) })

	client, err := greet(t.Context(), polled(early))
	require.NoError(t, err)
	require.NoError(t, client.Close())

	cancel()
	wg.Wait()

	var config net.ListenConfig

	closed, err := config.Listen(t.Context(), "unix", filepath.Join(t.TempDir(), "closed.sock"))
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	var out strings.Builder

	failing := zerolog.New(&out)

	(&Socket{ln: closed, log: &failing}).Serve(t.Context(), srv)
	assert.Contains(t, out.String(), "remote control stopped")
}
