// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"os"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// withPlaylists runs a command with the playlists of a data directory. While gofi runs, they are
// the running gofi's. Otherwise they are a session's of the command's own, whose adds take from the
// saved queue gofi resumes.
//
// Parameters:
//   - ctx: bounds connecting, opening, and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of the command and of closing what it ran with, joined, or the connect
//     or open failure.
func withPlaylists(
	ctx context.Context, dataDir string, fn func(ctx context.Context, svc playlists.Service) error,
) error {
	return session.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(client *ipc.Client) playlists.Service { return playlists.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) playlists.Service { return libraryOf(sess) },
		fn,
	)
}

// libraryOf returns the playlists of a session of the command's own.
//
// Its adds take from the saved queue gofi resumes. It tells which entries can still play from
// what the session's database records and the local files.
//
// Parameters:
//   - sess: the session.
//
// Returns:
//   - *playlists.Library: the playlists.
func libraryOf(sess *session.Session) *playlists.Library {
	return playlists.NewLibrary(sess.Store, resume.LoadFrom(sess.Store), availability.New(sess.Store, os.Stat))
}
