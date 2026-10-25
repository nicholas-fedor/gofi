// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// Artists returns one page of the user's album artists, sorted by name. Each artist's Ref is
// its item ID, which selects its albums through [media.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - media.Page[media.Artist]: the artists, and how many the listing holds.
//   - error: [media.ErrBadListQuery], or the call failure.
func (s *server) Artists(ctx context.Context, query media.ListQuery) (media.Page[media.Artist], error) {
	err := media.CheckListQuery(query)
	if err != nil {
		return media.Page[media.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.AlbumArtists(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return media.Page[media.Artist]{}, err
	}

	return media.Page[media.Artist]{Items: media.Convert(items, s.artist), Total: total}, nil
}

// Tracks returns one page of the user's tracks, sorted by album artist, album, disc and track.
// Each track's Ref is its item ID.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - media.Page[media.Track]: the playable tracks, and how many the listing holds.
//   - error: [media.ErrBadListQuery], or the call failure.
func (s *server) Tracks(ctx context.Context, query media.ListQuery) (media.Page[media.Track], error) {
	err := media.CheckListQuery(query)
	if err != nil {
		return media.Page[media.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, total, err := s.client.Tracks(ctx, s.userID, query.Offset, query.Limit)
	if err != nil {
		return media.Page[media.Track]{}, err
	}

	return media.Page[media.Track]{Items: media.Playable(items, s.track), Total: total}, nil
}
