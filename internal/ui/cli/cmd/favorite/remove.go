// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// removeFavorite unmarks what a target names as a favorite: the item playing, its album or artist,
// or a station. While gofi runs, the item is the running gofi's. Otherwise it is the saved
// queue's.
//
// Parameters:
//   - ctx: bounds connecting, the reads and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - target: what to unmark.
//
// Returns:
//   - error: a favorites error, or the connect, read or write failure.
func removeFavorite(ctx context.Context, out io.Writer, dataDir string, target favorites.Target) error {
	return withFavorites(ctx, dataDir, func(ctx context.Context, svc favorites.Service) error {
		fav, removed, err := svc.Unmark(ctx, target)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the favorites errors say what failed.
		}

		if !removed {
			return output.Line(out, "The %s %s is not a favorite.\n", fav.Kind, describe(&fav))
		}

		return output.Line(out, "Removed the %s %s from your favorites.\n", fav.Kind, describe(&fav))
	})
}
