// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// AddFavorite marks what a target names as one of the instance's favorites: its current item,
// that item's album or artist, or a station.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: what to mark.
//
// Returns:
//   - favorites.Favorite: the favorite's kind, title and artist.
//   - bool: whether it was not a favorite before.
//   - error: the call failure, a [CodeInvalidParams] error for nothing playing, an item that
//     cannot be a favorite of the kind, or a station not added or of a name no station has.
func (c *Client) AddFavorite(ctx context.Context, target favorites.Target) (favorites.Favorite, bool, error) {
	return c.favoriteCall(ctx, methodFavoriteAdd, target)
}

// ClearHistory deletes every play of the instance's history.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - int: how many plays there were.
//   - error: the call failure.
func (c *Client) ClearHistory(ctx context.Context) (int, error) {
	var result historyClearedResult

	err := c.call(ctx, methodHistoryClear, nil, &result)
	if err != nil {
		return 0, err
	}

	return result.Cleared, nil
}

// RemoveFavorite unmarks what a target names as one of the instance's favorites.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: what to unmark.
//
// Returns:
//   - favorites.Favorite: the favorite's kind, title and artist.
//   - bool: whether it was a favorite.
//   - error: the call failure, or a [CodeInvalidParams] error as [Client.AddFavorite] returns.
func (c *Client) RemoveFavorite(ctx context.Context, target favorites.Target) (favorites.Favorite, bool, error) {
	return c.favoriteCall(ctx, methodFavoriteRemove, target)
}

// favoriteCall sends a call that marks or unmarks a favorite.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: the method name.
//   - target: what to mark or unmark.
//
// Returns:
//   - favorites.Favorite: the favorite's kind, title and artist.
//   - bool: whether the call changed the favorites.
//   - error: the call failure.
func (c *Client) favoriteCall(
	ctx context.Context, method string, target favorites.Target,
) (favorites.Favorite, bool, error) {
	var result favoriteResult

	err := c.call(ctx, method, favoriteParams{Kind: target.Kind.String(), Station: target.Station}, &result)
	if err != nil {
		return favorites.Favorite{}, false, err
	}

	kind, err := favorites.ParseKind(result.Kind)
	if err != nil {
		kind = favorites.AnyKind
	}

	return favorites.Favorite{
		Added: time.Time{}, StationAdded: time.Time{}, Source: "", Ref: "", Title: result.Title, Artist: result.Artist,
		Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: kind, Availability: playlists.Available,
	}, result.Changed, nil
}
