// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// Search finds the user's album artists, albums and tracks whose names match query. The client
// sends the requests at once. A search of one kind sends the one request of that kind. The
// search finds no playlists, so a search of playlists sends no request.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - catalog.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *server) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	switch kind {
	case catalog.KindArtists:
		return s.searchWithin(ctx, query, api.Limits{Artists: limit, Albums: 0, Tracks: 0})
	case catalog.KindAlbums:
		return s.searchWithin(ctx, query, api.Limits{Artists: 0, Albums: limit, Tracks: 0})
	case catalog.KindTracks:
		return s.searchWithin(ctx, query, api.Limits{Artists: 0, Albums: 0, Tracks: limit})
	case catalog.KindPlaylists:
		return catalog.Results{}, nil
	case catalog.KindAll:
		return s.searchWithin(ctx, query, api.Limits{Artists: limit, Albums: limit, Tracks: limit})
	default:
		return s.searchWithin(ctx, query, api.Limits{Artists: limit, Albums: limit, Tracks: limit})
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
//   - catalog.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *server) searchWithin(
	ctx context.Context, query string, limits api.Limits,
) (catalog.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	artists, albums, tracks, err := s.client.SearchWithin(ctx, s.userID, query, limits)
	if err != nil {
		return catalog.Results{}, err
	}

	return catalog.Results{
		Artists:   catalog.Convert(artists, s.artist),
		Albums:    catalog.Convert(albums, s.album),
		Tracks:    catalog.Playable(tracks, s.track),
		Playlists: nil,
	}, nil
}
