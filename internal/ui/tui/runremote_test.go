// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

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

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// testAdmins returns the admins of a session for the tests that build the model from the
// settings: a library admin over the session, and no account admin.
//
// Parameters:
//   - sess: the session.
//
// Returns:
//   - *instanceAdmins: the admins.
func testAdmins(sess *session.Session) *instanceAdmins {
	return &instanceAdmins{
		accounts: nil,
		library:  newLibraryAdmin(sess.Store, sess.Settings, nil),
		radio:    radioLinks{directory: nil, picks: nil},
	}
}

// TestListenRemote covers binding the session's socket, which a command then reaches, and a
// socket that cannot be bound leaving remote control off with a warning.
func TestListenRemote(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	log := zerolog.Nop()

	ln := listenRemote(t.Context(), sess, &log)
	require.NotNil(t, ln)
	require.NoError(t, closeRemote(ln))
	require.NoError(t, closeRemote(nil), "nothing to close without a socket")

	// A regular file where the socket goes is not replaced.
	require.NoError(t, os.WriteFile(sess.Dirs.Socket(), nil, 0o600))
	t.Cleanup(func() { _ = os.Remove(sess.Dirs.Socket()) })

	var out strings.Builder

	warned := zerolog.New(&out)

	assert.Nil(t, listenRemote(t.Context(), sess, &warned))
	assert.Contains(t, out.String(), "remote control is off")
}

// TestServeRemote covers serving the socket until the context ends, answering a command in the
// meantime, nothing served without a socket, and a socket that fails logged.
func TestServeRemote(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	srv := ipc.NewServer(mocks.NewMockController(t), mocks.NewMockResolver(t), mocks.NewMockConfigurer(t),
		mocks.NewMockKeeper(t), &log)

	serveRemote(t.Context(), nil, srv, &log)

	path := filepath.Join(t.TempDir(), "gofi.sock")

	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { serveRemote(ctx, ln, srv, &log) })

	client, err := ipc.Dial(t.Context(), path)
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

	serveRemote(t.Context(), closed, srv, &failing)
	assert.Contains(t, out.String(), "remote control stopped")
}
