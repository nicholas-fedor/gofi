// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Favorites answers the favorite marks' questions from the keys it holds, as the favorites of a
// board answer them. Any item is the favorite of its own source and ref. So a board's current
// item is a favorite while its key is held, whether it is a track or a station's stream. No stream
// is a favorite station.
type Favorites struct {
	// Keys holds the favorite keys.
	Keys map[favorites.Key]bool
}

// FavoritesOf returns the favorites of a board whose current item is a favorite.
//
// Parameters:
//   - st: the board's playback state.
//
// Returns:
//   - Favorites: the favorites, holding the current item's key, or none while nothing is current.
func FavoritesOf(st *playback.State) Favorites {
	keys := map[favorites.Key]bool{}

	if item, ok := st.CurrentItem(); ok {
		keys[favorites.TrackKey(item.Source, item.Ref)] = true
	}

	return Favorites{Keys: keys}
}

// Current returns the favorite of an item: its source and ref, as a track.
//
// Parameters:
//   - _: unused.
//   - item: the item.
//   - _: unused.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: always nil.
func (Favorites) Current(_ context.Context, item *queue.Item, _ favorites.Kind) (favorites.Favorite, error) {
	return favorites.Favorite{
		Added: time.Time{}, Source: item.Source, Ref: item.Ref, Title: item.Title,
		Artist: "", Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: favorites.KindTrack,
		Availability: availability.Available,
	}, nil
}

// CurrentIs reports whether an item is a favorite: whether its key, as Current makes it, is held.
//
// Parameters:
//   - ctx: unused.
//   - item: the item.
//
// Returns:
//   - bool: whether the item's key is held.
//   - error: always nil.
func (f Favorites) CurrentIs(ctx context.Context, item *queue.Item) (bool, error) {
	fav, err := f.Current(ctx, item, favorites.KindTrack)
	if err != nil {
		return false, err
	}

	return f.Keys[fav.Key()], nil
}

// Is answers which keys are favorites.
//
// Parameters:
//   - _: unused.
//   - keys: the keys.
//
// Returns:
//   - map[favorites.Key]bool: true for each held key.
//   - error: always nil.
func (f Favorites) Is(_ context.Context, keys []favorites.Key) (map[favorites.Key]bool, error) {
	found := make(map[favorites.Key]bool, len(keys))

	for _, key := range keys {
		if f.Keys[key] {
			found[key] = true
		}
	}

	return found, nil
}

// Streams answers that no stream is a favorite station.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - map[string]bool: no answers.
//   - error: always nil.
func (Favorites) Streams(context.Context, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
