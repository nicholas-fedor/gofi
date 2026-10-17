// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// Search finds the user's album artists, albums and tracks whose names match query. The client
// sends its three requests at once.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - sources.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *jellyfinServer) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	return s.searchWithin(ctx, query, jellyfin.Limits{Artists: limit, Albums: limit, Tracks: limit})
}

// SearchKind finds the matches of one kind for query, through the one request of that kind that
// Search sends with the others.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - kind: the kind of match to return, which Search returns with the others for
//     [search.KindAll].
//   - limit: the most matches to return. Below 1 sends no request.
//
// Returns:
//   - sources.Results: the matches of kind, in the server's order of relevance.
//   - error: the call failure.
func (s *jellyfinServer) SearchKind(
	ctx context.Context, query string, kind search.Kind, limit int,
) (sources.Results, error) {
	switch kind {
	case search.KindArtists:
		return s.searchWithin(ctx, query, jellyfin.Limits{Artists: limit, Albums: 0, Tracks: 0})
	case search.KindAlbums:
		return s.searchWithin(ctx, query, jellyfin.Limits{Artists: 0, Albums: limit, Tracks: 0})
	case search.KindTracks:
		return s.searchWithin(ctx, query, jellyfin.Limits{Artists: 0, Albums: 0, Tracks: limit})
	case search.KindAll:
		return s.Search(ctx, query, limit)
	default:
		return s.Search(ctx, query, limit)
	}
}

// searchWithin finds the user's album artists, albums and tracks whose names match query, up to
// the limit of each kind. The client sends the requests at once.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the words to match.
//   - limits: the most matches of each kind, where 0 asks for none.
//
// Returns:
//   - sources.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *jellyfinServer) searchWithin(
	ctx context.Context, query string, limits jellyfin.Limits,
) (sources.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	artists, albums, tracks, err := s.client.SearchWithin(ctx, s.userID, query, limits)
	if err != nil {
		return sources.Results{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Results{
		Artists:   listing.Convert(artists, s.artist),
		Albums:    listing.Convert(albums, s.album),
		Tracks:    listing.Playable(tracks, s.track),
		Playlists: nil,
	}, nil
}
