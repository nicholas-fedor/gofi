// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Playlists returns one page of the server's audio playlists through a single request with the
// listing's total. They are the playlists of the account the token belongs to.
//
// Parameters:
//   - ctx: bounds the call.
//   - start: how many playlists to skip.
//   - size: the most playlists to return, at least 1.
//
// Returns:
//   - []Metadata: the playlists, none past the end. A playlist's rating key selects its entries
//     in [MediaServer.PlaylistItems], and [Metadata.Art] names its image for [MediaServer.Image].
//   - int: the number of audio playlists.
//   - error: [ErrBadPage] before any request, or the call failure.
func (s *MediaServer) Playlists(ctx context.Context, start, size int) ([]Metadata, int, error) {
	return s.pageAt(ctx, s.base.JoinPath("playlists"), url.Values{"playlistType": {"audio"}}, start, size)
}

// PlaylistItems returns one page of a playlist's entries in playlist order, through a single
// request with the playlist's total. Entries come with their files, without their streams.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//   - start: how many entries to skip.
//   - size: the most entries to return, at least 1.
//
// Returns:
//   - []Metadata: the entries, none past the end.
//   - int: the number of entries in the playlist.
//   - error: [ErrBadKey] or [ErrBadPage] before any request, [ErrNotFound] for a playlist the
//     server does not have, or the call failure.
func (s *MediaServer) PlaylistItems(ctx context.Context, ratingKey string, start, size int) ([]Metadata, int, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return nil, 0, err
	}

	return s.pageAt(ctx, s.base.JoinPath("playlists", ratingKey, "items"), url.Values{}, start, size)
}

// Art returns the server path of a playlist's image: its own poster, or else the composite the
// server builds from its entries' covers.
//
// Returns:
//   - string: the path, for [MediaServer.Image], or "" when the playlist has neither.
func (m *Metadata) Art() string {
	return cmp.Or(m.Thumb, m.Composite)
}

// pageAt returns one page of the listing at target, through a single request. A page of none
// is refused. Some servers read it as no limit, which is slow on a large listing.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the listing's URL, without a query.
//   - query: the listing's parameters, to which the page is added.
//   - start: how many items to skip.
//   - size: the most items to return, at least 1.
//
// Returns:
//   - []Metadata: the items, none past the end.
//   - int: the number of items the listing holds, as the server reports it.
//   - error: [ErrBadPage] before any request, or the call failure.
func (s *MediaServer) pageAt(
	ctx context.Context, target *url.URL, query url.Values, start, size int,
) ([]Metadata, int, error) {
	if start < 0 || size < 1 {
		return nil, 0, fmt.Errorf("%d items from %d: %w", size, start, ErrBadPage)
	}

	query.Set("X-Plex-Container-Start", strconv.Itoa(start))
	query.Set("X-Plex-Container-Size", strconv.Itoa(size))

	target.RawQuery = query.Encode()

	var result listResponse

	err := getJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, 0, err
	}

	items := result.MediaContainer.items()

	// A server that ignores the paging sends more than asked for, so the page is cut to size.
	return items[:min(len(items), size)], result.MediaContainer.TotalSize, nil
}
