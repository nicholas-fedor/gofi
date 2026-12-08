// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Playlist listings.
const (
	// typePlaylist is the item type of playlists.
	typePlaylist = "Playlist"
	// playlistFields asks for a playlist's entry count and length, which the server sends only
	// when asked.
	playlistFields = "ChildCount,CumulativeRunTimeTicks"
	// itemPage is the most items in one request of a whole listing, such as a playlist's entries
	// or every playlist.
	//
	// A longer listing takes several requests.
	itemPage = 500
)

// Playlists returns one page of the playlists the user may play, in an order the server sorts
// them in.
//
// Each comes with its entry count and length. Playlists of videos list too, because the entry
// count includes entries of any kind. Jellyfin's item listing sorts by the ItemSortBy values its
// API documents, at https://api.jellyfin.org/#tag/Items/operation/GetItems. Those hold
// DateCreated and SortName, and no entry count.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose playlists are listed.
//   - page: the page and its order, the newest first or by name, either way.
//
// Returns:
//   - []Item: the playlists, fewer than the page's limit only at the end of the listing. An ID selects the
//     playlist's tracks in [Client.PlaylistTracks] and its image in [Client.PrimaryImage].
//   - int: how many playlists the whole listing holds.
//   - error: [catalog.ErrUnsupportedSort] for another order, before any request, or the call
//     failure.
func (c *Client) Playlists(
	ctx context.Context, userID string, page *catalog.PlaylistQuery,
) ([]Item, int, error) {
	sortBy, sortOrder, err := playlistOrder(page)
	if err != nil {
		return nil, 0, err
	}

	query := playlistQuery(userID)
	query.Set("SortBy", sortBy)
	query.Set("SortOrder", sortOrder)

	items, total, err := c.page(ctx, "/Items", query, page.Offset, page.Limit)
	if err != nil {
		return nil, 0, fmt.Errorf("playlists: %w", err)
	}

	return items, total, nil
}

// AllPlaylists returns every playlist the user may play, by name.
//
// It reads them in pages of 500 until the listing's total, so it sends as many requests as the
// listing's length takes, and reads at most 100,000 playlists. Each comes with its entry count and
// length, as [Client.Playlists] gives them.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user whose playlists are listed.
//
// Returns:
//   - []Item: the playlists.
//   - error: the call failure.
func (c *Client) AllPlaylists(ctx context.Context, userID string) ([]Item, error) {
	lists, err := catalog.Collect(ctx, itemPage, func(ctx context.Context, offset int) (catalog.Page[Item], error) {
		query := playlistQuery(userID)
		query.Set("SortBy", "SortName")
		query.Set("SortOrder", "Ascending")

		items, total, pageErr := c.page(ctx, "/Items", query, offset, itemPage)

		return catalog.Page[Item]{Items: items, Total: total}, pageErr
	})
	if err != nil {
		return nil, fmt.Errorf("playlists: %w", err)
	}

	return lists, nil
}

// PlaylistTracks returns a playlist's audio entries in playlist order, as
// [Client.PlaylistEntries] lists them. A playlist can hold videos too, which are left out.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user playing the playlist.
//   - playlistID: the playlist's item ID.
//
// Returns:
//   - []Item: the audio entries.
//   - error: the failures [Client.PlaylistEntries] returns.
func (c *Client) PlaylistTracks(ctx context.Context, userID, playlistID string) ([]Item, error) {
	entries, err := c.PlaylistEntries(ctx, userID, playlistID)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(entries, func(entry Item) bool { return entry.Type != typeAudio }), nil
}

// PlaylistEntries returns every entry of a playlist the user may see, in playlist order, with
// their genres, streams and entry IDs. It sends as many requests as the playlist's length takes,
// and reads at most 100,000 entries.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user playing the playlist.
//   - playlistID: the playlist's item ID.
//
// Returns:
//   - []Item: the entries, of any kind.
//   - error: [ErrNotFound] for a playlist the server does not have, or for an empty playlist
//     ID without a request. Otherwise the call failure.
func (c *Client) PlaylistEntries(ctx context.Context, userID, playlistID string) ([]Item, error) {
	if playlistID == "" {
		return nil, fmt.Errorf("playlist tracks: %w", ErrNotFound)
	}

	path := playlistPath(playlistID) + "/Items"

	entries, err := catalog.Collect(ctx, itemPage, func(ctx context.Context, offset int) (catalog.Page[Item], error) {
		query := userQuery(userID)
		query.Set("Fields", trackFields)

		items, total, pageErr := c.page(ctx, path, query, offset, itemPage)

		return catalog.Page[Item]{Items: items, Total: total}, pageErr
	})
	if err != nil {
		return nil, fmt.Errorf("playlist tracks: %w", err)
	}

	return entries, nil
}

// PlaylistLength returns a playlist's length: its cumulative length, or its own when the server
// sends only that.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (it *Item) PlaylistLength() time.Duration {
	length, ok := audio.FrameTime(cmp.Or(it.CumulativeRunTimeTicks, it.RunTimeTicks), ticksPerSecond)
	if !ok {
		return 0
	}

	return length
}

// playlistOrder returns the SortBy and SortOrder parameters that list the user's playlists in an
// order the server sorts them in.
//
// The newest first falls to the name among playlists of one date, since some server versions add
// no tiebreak of their own. Reversed runs the first field the other way.
//
// Parameters:
//   - page: the listing, whose order and direction are read.
//
// Returns:
//   - sortBy: the SortBy parameter.
//   - sortOrder: the SortOrder parameter, one direction for each SortBy field.
//   - err: [catalog.ErrUnsupportedSort] for an order the server does not sort playlists in.
//
//nolint:nonamedreturns // Same-type returns need names.
func playlistOrder(page *catalog.PlaylistQuery) (sortBy, sortOrder string, err error) {
	switch page.Sort {
	case catalog.PlaylistAdded:
		sortBy, sortOrder = byDateCreated, newestThenName
	case catalog.PlaylistName:
		sortBy, sortOrder = "SortName", orderAscending
	default:
		return "", "", fmt.Errorf("playlists: %w: %s", catalog.ErrUnsupportedSort, page.Sort)
	}

	if page.Reversed {
		sortOrder = flipFirst(sortOrder)
	}

	return sortBy, sortOrder, nil
}

// playlistQuery returns the /Items parameters of a listing of the user's playlists, which asks for
// each playlist's entry count and length.
//
// Parameters:
//   - userID: the user whose playlists are listed.
//
// Returns:
//   - [url.Values]: the parameters.
func playlistQuery(userID string) url.Values {
	query := listQuery(userID, typePlaylist)
	query.Set("Fields", playlistFields)

	return query
}

// playlistPath returns the API path of a playlist.
//
// Parameters:
//   - playlistID: the playlist's item ID.
//
// Returns:
//   - string: the path, such as /Playlists/abc.
func playlistPath(playlistID string) string {
	return "/Playlists/" + url.PathEscape(playlistID)
}
