// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"context"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Serve plays the running gofi of a data directory until the test ends: it opens the
// directory's session, which holds the instance lock, and serves keeper and the session's own
// settings on the directory's socket. The playback methods reach mocks that expect no call.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - keeper: makes the changes the source, radio and library methods ask for.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func Serve(t *testing.T, dataDir string, keeper ipc.Keeper) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), dataDir)
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := ipc.NewServer(mocks.NewMockController(t), mocks.NewMockResolver(t), sess.Settings, keeper, &log)

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, sess.Close())
	})

	return sess
}
