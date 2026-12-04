// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// searchAll finds the tracks and playlists that match query, asking SoundCloud for both at once.
// The tracks are those SoundCloud lets the account play or preview, as its search does by
// default. Each track's [catalog.Availability] is remembered.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the words to match.
//   - limit: the most tracks and the most playlists to return.
//
// Returns:
//   - catalog.Results: the tracks and playlists, in SoundCloud's order.
//   - error: as the API calls return, the first failure when both fail.
func (s *service) searchAll(ctx context.Context, query string, limit int) (catalog.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 {
		return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
	}

	var (
		tracks          []catalog.Track
		lists           []catalog.Playlist
		trackErr, lsErr error
		wg              sync.WaitGroup
	)

	wg.Go(func() { tracks, trackErr = s.searchTracks(ctx, query, limit) })
	wg.Go(func() { lists, lsErr = s.searchPlaylists(ctx, query, limit) })
	wg.Wait()

	if trackErr != nil && lsErr != nil {
		return catalog.Results{}, errors.Join(trackErr, lsErr)
	}

	// One kind that answered still shows, as a search of one kind would.
	return catalog.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: lists}, nil
}

// Search finds the tracks and playlists that match query, or the matches of one kind alone:
// tracks or playlists. SoundCloud has neither artists nor albums, so those find nothing.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the words to match.
//   - kind: the kind of match, or [catalog.KindAll] for every kind.
//   - limit: the most matches to return.
//
// Returns:
//   - catalog.Results: the matches of kind.
//   - error: as the API call returns.
func (s *service) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	empty := catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}

	if strings.TrimSpace(query) == "" || limit < 1 {
		return empty, nil
	}

	switch kind {
	case catalog.KindTracks:
		tracks, err := s.searchTracks(ctx, query, limit)

		empty.Tracks = tracks

		return empty, err
	case catalog.KindPlaylists:
		lists, err := s.searchPlaylists(ctx, query, limit)

		empty.Playlists = lists

		return empty, err
	case catalog.KindAll:
		return s.searchAll(ctx, query, limit)
	case catalog.KindArtists, catalog.KindAlbums:
		return empty, nil
	default:
		return empty, nil
	}
}

// searchTracks asks SoundCloud's track search for one page.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the words to match.
//   - limit: the most tracks.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: an error for a link off the API's host, [auth.ErrSignedOut] wrapped with
//     [source.ErrSignIn], [auth.ErrRateLimited], a not-found error, an error with the status and
//     SoundCloud's message for any other error answer, [auth.ErrBadResponse], or the request
//     failure with its URL redacted.
func (s *service) searchTracks(ctx context.Context, query string, limit int) ([]catalog.Track, error) {
	var found page[track]

	err := s.api.get(ctx, s.api.path(listQuery(limit, "q", query), "tracks"), &found)
	if err != nil {
		return nil, fmt.Errorf("search SoundCloud's tracks: %w", err)
	}

	return s.tracksOf(found.Collection[:min(len(found.Collection), limit)]), nil
}

// searchPlaylists asks SoundCloud's playlist search for one page, without the playlists'
// tracks.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the words to match.
//   - limit: the most playlists.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - error: an error for a link off the API's host, [auth.ErrSignedOut] wrapped with
//     [source.ErrSignIn], [auth.ErrRateLimited], a not-found error, an error with the status and
//     SoundCloud's message for any other error answer, [auth.ErrBadResponse], or the request
//     failure with its URL redacted.
func (s *service) searchPlaylists(ctx context.Context, query string, limit int) ([]catalog.Playlist, error) {
	var found page[playlist]

	err := s.api.get(ctx, s.api.path(listQuery(limit, "q", query, "show_tracks", "false"), "playlists"), &found)
	if err != nil {
		return nil, fmt.Errorf("search SoundCloud's playlists: %w", err)
	}

	lists := make([]catalog.Playlist, 0, len(found.Collection))

	for i := range found.Collection[:min(len(found.Collection), limit)] {
		if playlistURN.MatchString(found.Collection[i].URN) {
			lists = append(lists, s.playlistOf(&found.Collection[i]))
		}
	}

	return lists, nil
}
