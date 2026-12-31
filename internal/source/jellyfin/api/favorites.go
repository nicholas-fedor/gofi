// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Favorites are the tracks, albums, and artists the user marked as favorites.
type Favorites struct {
	// Tracks are the favorite tracks.
	Tracks []Item
	// Albums are the favorite albums.
	Albums []Item
	// Artists are the favorite artists.
	Artists []Item
}

// typeArtist is the item type of artists.
const typeArtist = "MusicArtist"

// Favorites returns every track, album, and artist the user marked as a favorite, in name order, in
// as many requests as the listing takes.
//
// Each comes with its genres, when the server added it, and the name it sorts under. The server
// keeps no time of the mark.
//
// See https://api.jellyfin.org/#tag/Items/operation/GetItems for the listing.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user.
//
// Returns:
//   - Favorites: the favorites by kind, with each kind in name order.
//   - error: the call failure.
func (c *Client) Favorites(ctx context.Context, userID string) (Favorites, error) {
	favs, err := catalog.Collect(ctx, itemPage, func(ctx context.Context, offset int) (catalog.Page[Item], error) {
		query := listQuery(userID, strings.Join([]string{typeAudio, typeAlbum, typeArtist}, ","))
		query.Set("IsFavorite", "true")
		query.Set("SortBy", "SortName")
		query.Set("SortOrder", "Ascending")
		query.Set("Fields", listedFields)

		items, total, pageErr := c.page(ctx, "/Items", query, offset, itemPage)

		return catalog.Page[Item]{Items: items, Total: total, Skipped: 0}, pageErr
	})
	if err != nil {
		return Favorites{}, fmt.Errorf("favorites: %w", err)
	}

	var kinds Favorites

	for i := range favs {
		switch favs[i].Type {
		case typeAudio:
			kinds.Tracks = append(kinds.Tracks, favs[i])
		case typeAlbum:
			kinds.Albums = append(kinds.Albums, favs[i])
		case typeArtist:
			kinds.Artists = append(kinds.Artists, favs[i])
		default:
		}
	}

	return kinds, nil
}

// MarkFavorite marks an item as the user's favorite, or changes nothing when it is one already.
//
// See https://api.jellyfin.org/#tag/UserLibrary/operation/MarkFavoriteItem for the call.
//
// Parameters:
//   - ctx: bounds the request.
//   - userID: the user.
//   - itemID: the item ID.
//
// Returns:
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) MarkFavorite(ctx context.Context, userID, itemID string) error {
	return c.favorite(ctx, http.MethodPost, userID, itemID)
}

// UnmarkFavorite unmarks an item as the user's favorite. Unmarking an item that is no favorite
// changes nothing.
//
// See https://api.jellyfin.org/#tag/UserLibrary/operation/UnmarkFavoriteItem for the call.
//
// Parameters:
//   - ctx: bounds the request.
//   - userID: the user.
//   - itemID: the item ID.
//
// Returns:
//   - error: the failures [Client.MarkFavorite] returns.
func (c *Client) UnmarkFavorite(ctx context.Context, userID, itemID string) error {
	return c.favorite(ctx, http.MethodDelete, userID, itemID)
}

// favorite sends one request to the user's favorite of an item.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: POST to mark it, or DELETE to unmark it.
//   - userID: the user.
//   - itemID: the item ID.
//
// Returns:
//   - error: the failures [Client.MarkFavorite] returns.
func (c *Client) favorite(ctx context.Context, method, userID, itemID string) error {
	resp, err := c.do(ctx, method, "/UserFavoriteItems/"+url.PathEscape(itemID), url.Values{paramUser: {userID}}, nil)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}
