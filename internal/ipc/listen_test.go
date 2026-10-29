// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		require.ErrorIs(t, err, ErrNotSocket)

		kept, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "keep", string(kept), "the file is left alone")
	})

	t.Run("too long", func(t *testing.T) {
		t.Parallel()

		_, err := Listen(t.Context(), filepath.Join(t.TempDir(), strings.Repeat("s", maxSocketPath)))
		require.ErrorIs(t, err, ErrPathTooLong)
	})

	t.Run("missing directory", func(t *testing.T) {
		t.Parallel()

		_, err := Listen(t.Context(), filepath.Join(socketPath(t), "missing", "s"))
		require.Error(t, err)
	})
}
