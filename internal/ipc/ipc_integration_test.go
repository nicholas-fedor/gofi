// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
)

// TestLongRuntimeDir covers a runtime directory too deep for a socket: with nothing running, a
// command looking for gofi learns it is not running rather than that the path is too long, and
// once the instance binds its socket, which lives in the private temporary directory, the
// command finds it at the same path.
func TestLongRuntimeDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	// A short base keeps the socket within the limit where the temporary directory is deep.
	temp, err := os.MkdirTemp("", "gofi") //nolint:usetesting // t.TempDir names the test, too long for a socket on macOS.
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(temp) })

	resolved := dirs.Dirs{
		Data: filepath.Join(root, "data"), Config: filepath.Join(root, "config"), Cache: filepath.Join(root, "cache"),
		State: filepath.Join(root, "state"), Runtime: filepath.Join(root, strings.Repeat("r", dirs.MaxSocketPath), "gofi"),
		Temp: filepath.Join(temp, "gofi-test"),
	}

	path := resolved.Socket()
	require.LessOrEqual(t, len(path), dirs.MaxSocketPath)

	_, err = ipc.Dial(t.Context(), path)
	require.ErrorIs(t, err, ipc.ErrNotRunning, "nothing runs yet")

	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err, "the command finds the instance")
	require.NoError(t, client.Close())
}
