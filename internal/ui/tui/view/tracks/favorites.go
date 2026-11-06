// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// favoriteTracks lists the favorite tracks of one source, newest first, as the source lists its
// own tracks.
type favoriteTracks struct {
	// lister lists the favorites.
	lister view.FavoriteLister
	// key is the key of the source.
	key string
}

// The favorite tracks list as a source lists its own.
var _ source.TrackBrowser = favoriteTracks{lister: nil, key: ""}

// Tracks returns one page of the source's favorite tracks, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return.
//
// Returns:
//   - media.Page[media.Track]: the tracks, with how many favorite tracks the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b favoriteTracks) Tracks(ctx context.Context, query media.ListQuery) (media.Page[media.Track], error) {
	favs, err := b.lister.From(ctx, favorites.KindTrack, b.key, query)
	if err != nil {
		return media.Page[media.Track]{}, fmt.Errorf("list favorite tracks: %w", err)
	}

	rows := make([]media.Track, 0, len(favs.Items))

	for i := range favs.Items {
		rows = append(rows, favs.Items[i].AsTrack())
	}

	return media.Page[media.Track]{Items: rows, Total: favs.Total}, nil
}
