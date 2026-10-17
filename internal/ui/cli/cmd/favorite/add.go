// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// addFavorite marks what a target names as a favorite: the item playing, its album or artist, or
// a station. While gofi runs, the item is the running gofi's. Otherwise it is the saved queue's.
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
func addFavorite(ctx context.Context, out io.Writer, dataDir string, target favorites.Target) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper favoriteKeeper) error {
		fav, added, err := keeper.AddFavorite(ctx, target)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the favorites errors say what failed.
		}

		if !added {
			return output.Line(out, "The %s %s is already a favorite.\n", fav.Kind, describe(&fav))
		}

		return output.Line(out, "Added the %s %s to your favorites.\n", fav.Kind, describe(&fav))
	})
}
