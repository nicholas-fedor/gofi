// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// Search finds the artists, albums, and tracks that match query in every music library, through a
// hubs search of each library, one after another.
//
// A server may leave its music out of a search across its libraries. The matches of each kind keep
// the libraries' order, up to limit. The tracks found without their files are looked up together in
// one more call, and tracks still without a file are left out.
//
// A hubs search finds every kind in the one call and takes no kind to narrow it. A search of
// artists or of albums sends the hubs searches alone and finds no tracks, and its caller keeps the
// one kind. A search of playlists sends no request, since gofi shows no Plex playlists among the
// matches.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - query: the words to match, or a blank query to send no request.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most artists, albums, and tracks to return, where below 1 sends no request.
//
// Returns:
//   - catalog.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *server) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 || kind == catalog.KindPlaylists {
		return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
	}

	found, err := s.searchSections(ctx, query, limit)
	if err != nil {
		return catalog.Results{}, err
	}

	results := catalog.Results{
		Artists:   catalog.Convert(catalog.PageItems(found[pms.ItemArtist], 0, limit), s.artist),
		Albums:    catalog.Convert(catalog.PageItems(found[pms.ItemAlbum], 0, limit), s.album),
		Tracks:    nil,
		Playlists: nil,
	}

	if kind == catalog.KindArtists || kind == catalog.KindAlbums {
		return results, nil
	}

	tracks := catalog.PageItems(found[pms.ItemTrack], 0, limit)

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return catalog.Results{}, err
	}

	results.Tracks = catalog.Playable(tracks, s.track)

	return results, nil
}

// searchSections sends a hubs search to each music library and gathers the matches by type.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - query: the words to match.
//   - limit: the most matches of each type each library returns.
//
// Returns:
//   - map[string][]pms.Metadata: the matches by type, in the libraries' order.
//   - error: the first call failure.
func (s *server) searchSections(ctx context.Context, query string, limit int) (map[string][]pms.Metadata, error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return nil, err
	}

	found := map[string][]pms.Metadata{}

	for i := range sections {
		hubs, searchErr := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Hub, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return server.Search(callCtx, sections[i].Key, query, limit)
		})
		if searchErr != nil {
			return nil, searchErr
		}

		for j := range hubs {
			found[hubs[j].Type] = append(found[hubs[j].Type], hubs[j].Metadata...)
		}
	}

	return found, nil
}
