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

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
)

// TestBind covers binding a socket, which closes once, and a socket that cannot be bound leaving
// remote control off with a warning and nothing to close.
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

// TestSocketServe covers serving the socket until the context ends, answering a command in the
// meantime, and a socket that fails logged.
func TestSocketServe(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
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
