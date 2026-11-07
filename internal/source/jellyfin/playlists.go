// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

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
	// entryPage is the most entries one request for a playlist's entries asks for. A longer
	// playlist takes several requests.
	entryPage = 500
)

// Playlists returns one page of the playlists the user may play, sorted by name. Each comes with
// its entry count and length. Playlists of videos list too, because the entry count covers every
// kind of entry.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose playlists are listed.
//   - offset: how many playlists of the listing come before the page.
//   - limit: the most playlists the page holds.
//
// Returns:
//   - []Item: the playlists, fewer than limit only at the end of the listing. An ID selects the
//     playlist's tracks in [Client.PlaylistTracks] and its image in [Client.PrimaryImage].
//   - int: how many playlists the whole listing holds.
//   - error: the call failure.
func (c *Client) Playlists(ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
	query := listQuery(userID, typePlaylist)
	query.Set("SortBy", "SortName")
	query.Set("SortOrder", "Ascending")
	query.Set("Fields", playlistFields)

	items, total, err := c.page(ctx, "/Items", query, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("playlists: %w", err)
	}

	return items, total, nil
}

// PlaylistTracks returns a playlist's audio entries in playlist order, with their genres and
// streams. It sends as many requests as the playlist's length takes, and reads at most 100,000
// entries. A playlist can hold videos too, which are left out.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user playing the playlist.
//   - playlistID: the playlist's item ID.
//
// Returns:
//   - []Item: the audio entries.
//   - error: [ErrNotFound] for a playlist the server does not have, or for an empty playlist
//     ID without a request. Otherwise the call failure.
func (c *Client) PlaylistTracks(ctx context.Context, userID, playlistID string) ([]Item, error) {
	if playlistID == "" {
		return nil, fmt.Errorf("playlist tracks: %w", ErrNotFound)
	}

	path := "/Playlists/" + url.PathEscape(playlistID) + "/Items"

	entries, err := catalog.Collect(ctx, entryPage, func(ctx context.Context, offset int) (catalog.Page[Item], error) {
		query := userQuery(userID)
		query.Set("Fields", trackFields)

		items, total, pageErr := c.page(ctx, path, query, offset, entryPage)

		return catalog.Page[Item]{Items: items, Total: total}, pageErr
	})
	if err != nil {
		return nil, fmt.Errorf("playlist tracks: %w", err)
	}

	return slices.DeleteFunc(entries, func(entry Item) bool { return entry.Type != typeAudio }), nil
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
