// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// Search finds the user's album artists, albums and tracks whose names match query. The client
// sends the requests at once. A search of one kind sends the one request of that kind. The
// search finds no playlists, so a search of playlists sends no request.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - kind: the kind of match asked for, or [media.KindAll] for every kind.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - media.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *server) Search(ctx context.Context, query string, kind media.Kind, limit int) (media.Results, error) {
	switch kind {
	case media.KindArtists:
		return s.searchWithin(ctx, query, Limits{Artists: limit, Albums: 0, Tracks: 0})
	case media.KindAlbums:
		return s.searchWithin(ctx, query, Limits{Artists: 0, Albums: limit, Tracks: 0})
	case media.KindTracks:
		return s.searchWithin(ctx, query, Limits{Artists: 0, Albums: 0, Tracks: limit})
	case media.KindPlaylists:
		return media.Results{}, nil
	case media.KindAll:
		return s.searchWithin(ctx, query, Limits{Artists: limit, Albums: limit, Tracks: limit})
	default:
		return s.searchWithin(ctx, query, Limits{Artists: limit, Albums: limit, Tracks: limit})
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
//   - media.Results: the matches, in the server's order of relevance.
//   - error: the first call failure.
func (s *server) searchWithin(
	ctx context.Context, query string, limits Limits,
) (media.Results, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	artists, albums, tracks, err := s.client.SearchWithin(ctx, s.userID, query, limits)
	if err != nil {
		return media.Results{}, err
	}

	return media.Results{
		Artists:   media.Convert(artists, s.artist),
		Albums:    media.Convert(albums, s.album),
		Tracks:    media.Playable(tracks, s.track),
		Playlists: nil,
	}, nil
}
