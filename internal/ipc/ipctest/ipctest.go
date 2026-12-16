// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"context"
	"net/http"
	"os"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// Serve plays the running gofi of a data directory until the test ends. It opens the
// directory's session, which holds the instance lock. It serves the session's own settings on
// the directory's socket. The playback methods are served by mocks that expect no call.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func Serve(t *testing.T, dataDir string) *session.Session {
	t.Helper()

	return serveSession(t, dataDir, mocks.NewMockController(t), nil)
}

// ServeSearch plays the running gofi of a data directory as [Serve] does, with the source search
// method too. The method puts the sources in search through picker.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - picker: puts the sources in search.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServeSearch(t *testing.T, dataDir string, picker manager.Picker) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, _ *session.Session, _ remote.Deps) {
		manager.ServeSearch(srv, picker)
	}

	return serveSession(t, dataDir, mocks.NewMockController(t), serve)
}

// ServeScan plays the running gofi of a data directory as [Serve] does, with the scan method too.
// The method indexes the music folders through scanner.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - scanner: indexes the music folders.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServeScan(t *testing.T, dataDir string, scanner scan.LibraryScanner) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, _ *session.Session, _ remote.Deps) {
		scan.Serve(srv, scanner)
	}

	return serveSession(t, dataDir, mocks.NewMockController(t), serve)
}

// ServePodcasts plays the running gofi of a data directory as [Serve] does, with the podcast
// methods too. They keep the podcasts of the session's own database, whose feeds client fetches.
// Playing an episode calls the controller that the test passes in.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - ctrl: the controller the playback methods drive.
//   - client: fetches the feeds.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServePodcasts(
	t *testing.T, dataDir string, ctrl remote.Controller, client *http.Client,
) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, sess *session.Session, playing remote.Deps) {
		podcasts.Serve(srv, podcasts.NewLibrary(sess.Store, client), playing)
	}

	return serveSession(t, dataDir, ctrl, serve)
}

// ServePlaylists plays the running gofi of a data directory as [Serve] does, with the playlist
// methods too. They keep the playlists of the session's own database. An add takes from ctrl's
// queue, and a play drives ctrl.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - ctrl: the controller an add reads the queue of and a play drives.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServePlaylists(t *testing.T, dataDir string, ctrl remote.Controller) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, sess *session.Session, playing remote.Deps) {
		own := playlists.NewLibrary(sess.Store, queueOf(ctrl), availability.New(sess.Store, os.Stat))
		playlists.Serve(srv, own, ctrl, playing)
	}

	return serveSession(t, dataDir, ctrl, serve)
}

// ServeStations plays the running gofi of a data directory as [Serve] does, with the station
// methods too. They add, remove and import the stations of the session's own database.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServeStations(t *testing.T, dataDir string) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, sess *session.Session, _ remote.Deps) {
		stations.Serve(srv, stations.NewLibrary(sess.Store))
	}

	return serveSession(t, dataDir, mocks.NewMockController(t), serve)
}

// ServeFavorites plays the running gofi of a data directory as [Serve] does, with the favorite
// and history methods too. They keep the favorites and the plays of the session's own database.
// A favorite of the current item reads ctrl's queue.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - ctrl: the controller a favorite of the current item reads the queue of.
//
// Returns:
//   - *session.Session: the instance's session, whose database the test reads.
func ServeFavorites(t *testing.T, dataDir string, ctrl remote.Controller) *session.Session {
	t.Helper()

	serve := func(srv *ipc.Server, sess *session.Session, _ remote.Deps) {
		favs := favorites.NewLibrary(sess.Store, queueOf(ctrl), favorites.NewStoreChecker(sess.Store, os.Stat))
		favorites.Serve(srv, favs)
		history.Serve(srv, history.NewLog(sess.Store))
	}

	return serveSession(t, dataDir, ctrl, serve)
}

// queueOf returns what reads the queue of ctrl's snapshot, as the running gofi's libraries read
// its controller's queue.
//
// Parameters:
//   - ctrl: the controller.
//
// Returns:
//   - func(context.Context) (queue.Saved, error): reads the queue.
func queueOf(ctrl remote.Controller) func(ctx context.Context) (queue.Saved, error) {
	return func(ctx context.Context) (queue.Saved, error) {
		st, err := ctrl.State(ctx)
		if err != nil {
			return queue.Saved{}, err //nolint:wrapcheck // The mock's failure is the test's own.
		}

		return st.Saved(), nil
	}
}

// serveSession opens a data directory's session and serves it on the directory's socket until
// the test ends.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - ctrl: the controller the playback methods drive.
//   - serve: registers more methods on the server, given the session and the playback methods'
//     dependencies, or is nil to register none.
//
// Returns:
//   - *session.Session: the instance's session.
func serveSession(
	t *testing.T, dataDir string, ctrl remote.Controller,
	serve func(srv *ipc.Server, sess *session.Session, playing remote.Deps),
) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), dataDir)
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	playing := remote.Deps{
		Ctrl: ctrl, Folders: mocks.NewMockFolderExpander(t), Paths: mocks.NewMockPathResolver(t),
		Stations: mocks.NewMockStationResolver(t), Links: mocks.NewMockLinkResolver(t),
	}
	srv := ipc.NewServer(&ipc.ServerOptions{Takeover: nil, Quit: nil, Log: &log})
	settings.Serve(srv, sess.Settings)
	remote.Serve(srv, playing)

	if serve != nil {
		serve(srv, sess, playing)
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
