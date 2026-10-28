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
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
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
	t *testing.T, dataDir string, keeper ipc.Keeper, ctrl remote.Controller, client *http.Client,
) *session.Session {
	t.Helper()

	return serveSession(t, dataDir, keeper, ctrl, func(opts *ipc.ServerOptions, sess *session.Session) {
		opts.Podcasts = podcasts.NewLibrary(sess.Store, client)
	})
}

// ServePlaylists plays the running gofi of a data directory as [Serve] does, with the playlist
// methods too: they keep the playlists of the session's own database, and an add and a play
// drive ctrl.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - keeper: makes the changes the source, radio and library methods ask for.
//   - ctrl: the controller an add reads the queue of and a play drives.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServePlaylists(t *testing.T, dataDir string, keeper ipc.Keeper, ctrl remote.Controller) *session.Session {
	t.Helper()

	return serveSession(t, dataDir, keeper, ctrl, func(opts *ipc.ServerOptions, sess *session.Session) {
		opts.Playlists = playlists.NewLibrary(sess.Store)
	})
}

// ServeFavorites plays the running gofi of a data directory as [Serve] does, with the favorite
// and history methods too: they keep the favorites and the plays of the session's own database,
// and a favorite of the current item reads ctrl's queue.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - keeper: makes the changes the source, radio and library methods ask for.
//   - ctrl: the controller a favorite of the current item reads the queue of.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServeFavorites(t *testing.T, dataDir string, keeper ipc.Keeper, ctrl remote.Controller) *session.Session {
	t.Helper()

	return serveSession(t, dataDir, keeper, ctrl, func(opts *ipc.ServerOptions, sess *session.Session) {
		opts.Favorites, opts.History = favorites.NewLibrary(sess.Store), history.NewLog(sess.Store)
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
//   - use: gives the server the keepers of more methods, given the session, or is nil to add
//     none.
//
// Returns:
//   - *session.Session: the instance's session.
func serveSession(
	t *testing.T, dataDir string, keeper ipc.Keeper, ctrl remote.Controller,
	use func(opts *ipc.ServerOptions, sess *session.Session),
) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), dataDir)
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	playing := remote.Deps{
		Ctrl: ctrl, Paths: mocks.NewMockPathResolver(t), Stations: mocks.NewMockStationResolver(t),
		Links: mocks.NewMockLinkResolver(t),
	}
	opts := &ipc.ServerOptions{
		Ctrl: ctrl, Player: playing, Settings: sess.Settings, Keeper: keeper,
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Attacher: nil, Quit: nil, Log: &log,
	}

	if use != nil {
		use(opts, sess)
	}

	srv := ipc.NewServer(opts)
	remote.Serve(srv, playing)

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, sess.Close())
	})

	return sess
}
