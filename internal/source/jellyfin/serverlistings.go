// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Artists returns one page of the user's album artists, sorted by name. Each artist's Ref is
// its item ID, which selects its albums through [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.AlbumArtists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return catalog.Page[catalog.Artist]{Items: catalog.Convert(items, s.artist), Total: total}, nil
}

// Tracks returns one page of the user's tracks, sorted by album artist, album, disc and track.
// Each track's Ref is its item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable tracks, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{Items: catalog.Playable(items, s.track), Total: total}, nil
}
