// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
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

	return serveSession(t, dataDir, keeper, mocks.NewMockController(t), nil)
}

// ServePodcasts plays the running gofi of a data directory as [Serve] does, with the podcast
// methods too: they keep the podcasts of the session's own database, whose feeds client fetches,
// and podcast play drives ctrl.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - keeper: makes the changes the source, radio and library methods ask for.
//   - ctrl: the controller the playback methods drive.
//   - client: fetches the feeds.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServePodcasts(
	t *testing.T, dataDir string, keeper ipc.Keeper, ctrl ipc.Controller, client *http.Client,
) *session.Session {
	t.Helper()

	return serveSession(t, dataDir, keeper, ctrl, func(sess *session.Session) ipc.PodcastKeeper {
		return podcasts.NewLibrary(sess.Store, client)
	})
}

// serveSession opens a data directory's session and serves it on the directory's socket until
// the test ends.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - keeper: makes the changes the source, radio and library methods ask for.
//   - ctrl: the controller the playback methods drive.
//   - pods: returns the podcasts the podcast methods keep, or is nil to leave them out.
//
// Returns:
//   - *session.Session: the instance's session.
func serveSession(
	t *testing.T, dataDir string, keeper ipc.Keeper, ctrl ipc.Controller,
	pods func(sess *session.Session) ipc.PodcastKeeper,
) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), dataDir)
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := ipc.NewServer(ctrl, mocks.NewMockResolver(t), sess.Settings, keeper, &log)

	if pods != nil {
		srv.UsePodcasts(pods(sess))
	}

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, sess.Close())
	})

	return sess
}
