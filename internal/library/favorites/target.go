// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Target is what a favorite command names: the current item as a track, its album or its
// artist, or a station the user added by its name.
type Target struct {
	// Station is the name of the station, or "" for the current item.
	Station string
	// Kind is what of the current item to mark: [KindTrack], [KindAlbum] or [KindArtist]. A
	// station's target has [KindStation].
	Kind Kind
}

// Resolve returns the favorite a target names, of the current item of a queue or of a station.
//
// Parameters:
//   - ctx: bounds the station's lookup.
//   - queue: the queue, as the running gofi's state or the saved queue gives it.
//   - target: what to mark.
//
// Returns:
//   - Favorite: the favorite.
//   - error: [playlists.ErrNothingPlaying] with no current item, or the errors [Library.Current]
//     and [Library.Station] return.
func (l *Library) Resolve(ctx context.Context, queue *playback.Saved, target Target) (Favorite, error) {
	if target.Station != "" {
		return l.Station(ctx, target.Station)
	}

	items, err := playlists.Take(queue, playlists.PickCurrent)
	if err != nil {
		return Favorite{}, fmt.Errorf("find the current item: %w", err)
	}

	return l.Current(ctx, &items[0], target.Kind)
}
