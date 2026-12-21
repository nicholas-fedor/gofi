// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"errors"
	"os"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/favorite"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// errBadTarget is returned for --album or --artist with --station, and for an empty --station.
var errBadTarget = errors.New("--album and --artist go with --current, and --station takes a name")

// withFavorites runs a command with the favorites of a data directory. While gofi runs, they are
// the running gofi's. Otherwise they are a session's of the command's own, whose current item is
// the saved queue's.
//
// Parameters:
//   - ctx: bounds connecting, opening, and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of the command and of closing what it ran with, joined, or the connect
//     or open failure.
func withFavorites(
	ctx context.Context, dataDir string, fn func(ctx context.Context, svc favorites.Service) error,
) error {
	return session.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(client *ipc.Client) favorites.Service { return favorites.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) favorites.Service { return libraryOf(sess) },
		fn,
	)
}

// libraryOf returns the favorites of a session of the command's own.
//
// Its current item is the saved queue's. It tells which favorites can still play from what the
// session's database records and the local files.
//
// Parameters:
//   - sess: the session.
//
// Returns:
//   - *favorites.Library: the favorites.
func libraryOf(sess *session.Session) *favorites.Library {
	return favorites.NewLibrary(sess.Store, resume.LoadFrom(sess.Store), favorites.NewStoreChecker(sess.Store, os.Stat))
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

// targetOf returns what the flags of favorite add or remove name.
//
// Parameters:
//   - flags: the flags.
//
// Returns:
//   - favorites.Target: the target.
//   - error: a refusal of --album or --artist with --station.
func targetOf(flags *favorite.TargetFlags) (favorites.Target, error) {
	if flags.Station != "" {
		if flags.Album || flags.Artist {
			return favorites.Target{}, errBadTarget
		}

		return favorites.Target{Station: flags.Station, Kind: favorites.KindStation}, nil
	}

	switch {
	case flags.Album:
		return favorites.Target{Station: "", Kind: favorites.KindAlbum}, nil
	case flags.Artist:
		return favorites.Target{Station: "", Kind: favorites.KindArtist}, nil
	default:
		return favorites.Target{Station: "", Kind: favorites.KindTrack}, nil
	}
}
