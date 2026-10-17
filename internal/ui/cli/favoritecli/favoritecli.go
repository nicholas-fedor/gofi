// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favoritecli

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// favoriteKeeper changes the favorites: the running gofi, or the database of a session the
// command holds.
type favoriteKeeper interface {
	// AddFavorite marks what a target names, and reports whether it was not a favorite before.
	AddFavorite(ctx context.Context, target favorites.Target) (favorites.Favorite, bool, error)
	// RemoveFavorite unmarks what a target names, and reports whether it was a favorite.
	RemoveFavorite(ctx context.Context, target favorites.Target) (favorites.Favorite, bool, error)
}

// sessionFavorites keeps the favorites of a session, without a running gofi.
type sessionFavorites struct {
	// lib keeps the session's favorites.
	lib *favorites.Library
	// db is the session's database, whose saved queue holds the current item.
	db *store.Store
}

var (
	// The running gofi keeps the favorites.
	_ favoriteKeeper = (*ipc.Client)(nil)
	// A session keeps the favorites.
	_ favoriteKeeper = sessionFavorites{lib: nil, db: nil}
)

// Add marks what a target names as a favorite: the item playing, its album or artist, or a
// station. While gofi runs, the item is the running gofi's. Otherwise it is the saved queue's.
//
// Parameters:
//   - ctx: bounds connecting, the reads and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - target: what to mark.
//
// Returns:
//   - error: a favorites error such as [favorites.ErrNoAlbum] or nothing playing, or
//     the connect, read or write failure.
func Add(ctx context.Context, out io.Writer, dataDir string, target favorites.Target) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper favoriteKeeper) error {
		fav, added, err := keeper.AddFavorite(ctx, target)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the favorites errors say what failed.
		}

		if !added {
			return write(out, "The %s %s is already a favorite.\n", fav.Kind, describe(&fav))
		}

		return write(out, "Added the %s %s to your favorites.\n", fav.Kind, describe(&fav))
	})
}

// Remove unmarks what a target names as a favorite, as [Add] finds it.
//
// Parameters:
//   - ctx: bounds connecting, the reads and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - target: what to unmark.
//
// Returns:
//   - error: a favorites error, or the connect, read or write failure.
func Remove(ctx context.Context, out io.Writer, dataDir string, target favorites.Target) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper favoriteKeeper) error {
		fav, removed, err := keeper.RemoveFavorite(ctx, target)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the favorites errors say what failed.
		}

		if !removed {
			return write(out, "The %s %s is not a favorite.\n", fav.Kind, describe(&fav))
		}

		return write(out, "Removed the %s %s from your favorites.\n", fav.Kind, describe(&fav))
	})
}

// AddFavorite marks what a target names in the session, of the saved queue's current item.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - target: what to mark.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - bool: whether it was not a favorite before.
//   - error: a favorites error, or the read or write failure.
func (s sessionFavorites) AddFavorite(ctx context.Context, target favorites.Target) (favorites.Favorite, bool, error) {
	fav, err := s.resolve(ctx, target)
	if err != nil {
		return favorites.Favorite{}, false, err
	}

	added, err := s.lib.Add(ctx, &fav)
	if err != nil {
		return favorites.Favorite{}, false, err //nolint:wrapcheck // favorites errors already say what failed.
	}

	return fav, added, nil
}

// RemoveFavorite unmarks what a target names in the session, of the saved queue's current item.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - target: what to unmark.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - bool: whether it was a favorite.
//   - error: a favorites error, or the read or write failure.
func (s sessionFavorites) RemoveFavorite(
	ctx context.Context, target favorites.Target,
) (favorites.Favorite, bool, error) {
	fav, err := s.resolve(ctx, target)
	if err != nil {
		return favorites.Favorite{}, false, err
	}

	removed, err := s.lib.Remove(ctx, fav.Key())
	if err != nil {
		return favorites.Favorite{}, false, err //nolint:wrapcheck // favorites errors already say what failed.
	}

	return fav, removed, nil
}

// resolve returns the favorite a target names, of the saved queue's current item or a station.
//
// Parameters:
//   - ctx: bounds the reads.
//   - target: what to find.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: a favorites error, or the read failure.
func (s sessionFavorites) resolve(ctx context.Context, target favorites.Target) (favorites.Favorite, error) {
	var queue playback.Saved

	if target.Station == "" {
		saved, err := resume.Load(ctx, s.db)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("read the saved queue: %w", err)
		}

		queue = saved
	}

	return s.lib.Resolve(ctx, &queue, target) //nolint:wrapcheck // favorites errors already say what failed.
}

// withKeeper runs fn with the favorites of a data directory: the running gofi's while one runs,
// or a session's of the command's own otherwise.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withKeeper(ctx context.Context, dataDir string, fn func(ctx context.Context, keeper favoriteKeeper) error) error {
	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error {
			return fn(ctx, sessionFavorites{lib: favorites.NewLibrary(sess.Store), db: sess.Store})
		},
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

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
