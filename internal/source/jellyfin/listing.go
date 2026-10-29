// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// AlbumArtists returns one page of the user's album artists, sorted by name. The request asks
// for no item counts, which the server would work out for every artist on the page. So
// [Item.AlbumCount] is 0 unless the server sends it anyway.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - offset: how many artists of the listing come before the page.
//   - limit: the most artists the page holds.
//
// Returns:
//   - []Item: the artists, fewer than limit only at the end of the listing. An ID selects that
//     artist's albums in [Client.Albums].
//   - int: how many artists the whole listing holds.
//   - error: the call failure.
func (c *Client) AlbumArtists(ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
	// The artist listing takes no Recursive parameter, because it always covers the library.
	query := userQuery(userID)
	query.Set("SortBy", "SortName")
	query.Set("SortOrder", "Ascending")

	items, total, err := c.page(ctx, "/Artists/AlbumArtists", query, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("album artists: %w", err)
	}

	return items, total, nil
}

// Tracks returns one page of the user's tracks, sorted by album artist, album, disc number and
// track number. The request asks for the tracks' genres on top of the fields the server sends
// unasked. It does not ask for their streams, so each track's format is its container alone.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - offset: how many tracks of the listing come before the page.
//   - limit: the most tracks the page holds.
//
// Returns:
//   - []Item: the tracks, fewer than limit only at the end of the listing.
//   - int: how many tracks the whole listing holds.
//   - error: the call failure.
func (c *Client) Tracks(ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
	query := listQuery(userID, typeAudio)
	// SortName orders the tracks that have no disc or track number and breaks the remaining ties.
	// Adjacent pages then never repeat or skip a track. One sort order covers every key.
	query.Set("SortBy", "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName")
	query.Set("SortOrder", "Ascending")
	query.Set("Fields", listedTrackFields)

	items, total, err := c.page(ctx, "/Items", query, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("tracks: %w", err)
	}

	return items, total, nil
}

// page requests one page of a listing, counted in full.
//
// Parameters:
//   - ctx: bounds the call.
//   - path: the API path of the listing.
//   - query: the listing's parameters, which are changed.
//   - offset: how many items of the listing come before the page.
//   - limit: the most items the page holds.
//
// Returns:
//   - []Item: the items on the page.
//   - int: how many items the whole listing holds.
//   - error: the call failure.
func (c *Client) page(ctx context.Context, path string, query url.Values, offset, limit int) ([]Item, int, error) {
	query.Set("StartIndex", strconv.Itoa(offset))
	query.Set("Limit", strconv.Itoa(limit))
	query.Set("EnableTotalRecordCount", "true")

	var result itemsResult

	err := c.getJSON(ctx, path, query, &result)
	if err != nil {
		return nil, 0, err
	}

	return result.Items, result.TotalRecordCount, nil
}
