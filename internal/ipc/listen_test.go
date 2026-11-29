// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		assert.Equal(t, os.FileMode(socketMode), info.Mode().Perm())
	})

	t.Run("stale socket", func(t *testing.T) {
		t.Parallel()

		path := socketPath(t)

		// A listener that does not unlink on close leaves its socket behind, as a crash does.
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

// TestBind covers binding a socket, which closes once. It also covers a socket that cannot be
// bound, which leaves remote control off with a warning and nothing to close.
func TestBind(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.sock")
	log := zerolog.Nop()

	sock := Bind(t.Context(), path, &log)
	require.NotNil(t, sock.ln)
	require.NoError(t, sock.Close())

	// A regular file where the socket goes is not replaced.
	blocked := filepath.Join(t.TempDir(), "file.sock")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	var out strings.Builder

	warned := zerolog.New(&out)

	off := Bind(t.Context(), blocked, &warned)
	assert.Nil(t, off.ln)
	assert.Contains(t, out.String(), "remote control is off")
	require.NoError(t, off.Close(), "nothing to close without a socket")
	off.Serve(t.Context(), nil)
}

// TestSocketServe covers serving the socket until the context ends and answering a command in
// the meantime. It also covers a socket that fails being logged.
func TestSocketServe(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Log: &log,
	})

	path := filepath.Join(t.TempDir(), "gofi.sock")
	sock := Bind(t.Context(), path, &log)
	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { sock.Serve(ctx, srv) })

	client, err := Dial(t.Context(), path)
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

// Close closes a socket that stops before it serves.
//
// Returns:
//   - error: the close failure, or nil.
func (s *Socket) Close() error {
	if s.ln == nil {
		return nil
	}

	err := s.ln.Close()
	if err != nil {
		return fmt.Errorf("close the socket: %w", err)
	}

	return nil
}
