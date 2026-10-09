// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// NameID names an artist together with the ID of its artist item, as [Item] lists an item's
// artists.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type NameID struct {
	// ID identifies the artist item.
	ID string `json:"Id"`
	// Name is the artist's name.
	Name string `json:"Name"`
}

// Item types the listings ask for.
const (
	// typeAlbum is the item type of albums.
	typeAlbum = "MusicAlbum"
	// typeAudio is the item type of tracks.
	typeAudio = "Audio"
)

// Albums returns one page of the user's albums, the most recently added first.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - offset: how many albums of the listing come before the page.
//   - limit: the most albums the page holds.
//   - artistID: the ID of the album artist whose albums to list, or "" for every album.
//
// Returns:
//   - []Item: the albums, fewer than limit only at the end of the listing.
//   - int: how many albums the whole listing holds.
//   - error: the call failure.
func (c *Client) Albums(ctx context.Context, userID string, offset, limit int, artistID string) ([]Item, int, error) {
	query := listQuery(userID, typeAlbum)
	// SortName breaks ties between albums added at the same moment, so adjacent pages never
	// repeat or skip an album. Some server versions add no tiebreak of their own.
	query.Set("SortBy", "DateCreated,SortName")
	query.Set("SortOrder", "Descending,Ascending")
	query.Set("StartIndex", strconv.Itoa(offset))
	query.Set("Limit", strconv.Itoa(limit))
	query.Set("EnableTotalRecordCount", "true")

	if artistID != "" {
		query.Set("AlbumArtistIds", artistID)
	}

	var result itemsResult

	err := c.getJSON(ctx, "/Items", query, &result)
	if err != nil {
		return nil, 0, fmt.Errorf("albums: %w", err)
	}

	return result.Items, result.TotalRecordCount, nil
}

// AlbumTracks returns an album's tracks in disc and track order. The request covers the whole
// album, because the server keeps the tracks of an album stored in disc folders below those
// folders rather than below the album.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - albumID: the album's item ID.
//
// Returns:
//   - []Item: the tracks.
//   - error: [ErrNotFound] for an empty album ID, which sends no request, or the call failure.
func (c *Client) AlbumTracks(ctx context.Context, userID, albumID string) ([]Item, error) {
	if albumID == "" {
		// Without a parent, the server would list every track in the library.
		return nil, fmt.Errorf("album tracks: %w", ErrNotFound)
	}

	query := listQuery(userID, typeAudio)
	query.Set("ParentId", albumID)
	// SortName orders the tracks that have no disc or track number.
	query.Set("SortBy", "ParentIndexNumber,IndexNumber,SortName")
	query.Set("EnableTotalRecordCount", "false")

	var result itemsResult

	err := c.getJSON(ctx, "/Items", query, &result)
	if err != nil {
		return nil, fmt.Errorf("album tracks: %w", err)
	}

	return result.Items, nil
}

// listQuery returns the /Items parameters every listing shares. A listing covers everything
// below its parent.
//
// Parameters:
//   - userID: the user whose library is listed.
//   - itemType: the item type to list, such as [typeAlbum].
//
// Returns:
//   - [url.Values]: the parameters.
func listQuery(userID, itemType string) url.Values {
	query := userQuery(userID)
	query.Set("IncludeItemTypes", itemType)
	query.Set("Recursive", "true")

	return query
}

// userQuery returns the parameters every request about the user's library shares. They leave
// out images and user data, which the server would otherwise look up for every item.
//
// Parameters:
//   - userID: the user.
//
// Returns:
//   - [url.Values]: the parameters.
func userQuery(userID string) url.Values {
	return url.Values{
		"userId":         {userID},
		"EnableImages":   {"false"},
		"EnableUserData": {"false"},
	}
}
