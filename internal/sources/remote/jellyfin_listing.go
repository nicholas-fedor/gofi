// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// Artists returns one page of the user's album artists, sorted by name. Each artist's Ref is
// its item ID, which selects its albums through [sources.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists, and how many the listing holds.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *jellyfinServer) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.AlbumArtists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return sources.Page[sources.Artist]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Artist]{Items: listing.Convert(items, s.artist), Total: total}, nil
}

// Tracks returns one page of the user's tracks, sorted by album artist, album, disc and track.
// Each track's Ref is its item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the playable tracks, and how many the listing holds.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *jellyfinServer) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return sources.Page[sources.Track]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Track]{Items: listing.Playable(items, s.track), Total: total}, nil
}
