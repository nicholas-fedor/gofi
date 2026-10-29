// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// withFavorites runs fn with the favorites of a data directory. While gofi runs, they are the
// running gofi's. Otherwise they are a session's of the command's own, whose current item is
// the saved queue's.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withFavorites(
	ctx context.Context, dataDir string, fn func(ctx context.Context, svc favorites.Service) error,
) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(client *ipc.Client) favorites.Service { return favorites.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) favorites.Service {
			lib := favorites.NewLibrary(sess.Store)
			lib.UseQueue(resume.LoadFrom(sess.Store))

			return lib
		},
		fn,
	)
}

// describe names a favorite as the CLI shows it.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - string: such as Angel by Massive Attack, or a station's name.
func describe(fav *favorites.Favorite) string {
	if fav.Artist == "" || fav.Kind == favorites.KindArtist {
		return fav.Title
	}

	return fav.Title + " by " + fav.Artist
}
