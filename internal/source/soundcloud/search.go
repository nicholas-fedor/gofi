// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// searchAll finds the tracks and playlists that match query, asking SoundCloud for both at once.
// The tracks are those SoundCloud lets the account play or preview, as its search does by
// default. Each track's [media.Availability] is remembered.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the words to match.
//   - limit: the most tracks and the most playlists to return.
//
// Returns:
//   - media.Results: the tracks and playlists, in SoundCloud's order.
//   - error: as the API calls return, the first failure when both fail.
func (s *Source) searchAll(ctx context.Context, query string, limit int) (media.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 {
		return media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
	}

	var (
		tracks          []media.Track
		lists           []media.Playlist
		trackErr, lsErr error
		wg              sync.WaitGroup
	)

	wg.Go(func() { tracks, trackErr = s.searchTracks(ctx, query, limit) })
	wg.Go(func() { lists, lsErr = s.searchPlaylists(ctx, query, limit) })
	wg.Wait()

	if trackErr != nil && lsErr != nil {
		return media.Results{}, errors.Join(trackErr, lsErr)
	}

	// One kind that answered still shows, as a search of one kind would.
	return media.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: lists}, nil
}

// Search finds the tracks and playlists that match query, or the matches of one kind alone:
// tracks or playlists. SoundCloud has neither artists nor albums, so those find nothing.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the words to match.
//   - kind: the kind of match, or [media.KindAll] for every kind.
//   - limit: the most matches to return.
//
// Returns:
//   - media.Results: the matches of kind.
//   - error: as the API call returns.
func (s *Source) Search(ctx context.Context, query string, kind media.Kind, limit int) (media.Results, error) {
	empty := media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}

	if strings.TrimSpace(query) == "" || limit < 1 {
		return empty, nil
	}

	switch kind {
	case media.KindTracks:
		tracks, err := s.searchTracks(ctx, query, limit)

		empty.Tracks = tracks

		return empty, err
	case media.KindPlaylists:
		lists, err := s.searchPlaylists(ctx, query, limit)

		empty.Playlists = lists

		return empty, err
	case media.KindAll:
		return s.searchAll(ctx, query, limit)
	case media.KindArtists, media.KindAlbums:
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
//   - []media.Track: the tracks.
//   - error: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], [ErrNotFound], an [*APIError], [ErrBadResponse], or the
//     request failure with its URL redacted.
func (s *Source) searchTracks(ctx context.Context, query string, limit int) ([]media.Track, error) {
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
//   - []media.Playlist: the playlists.
//   - error: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], [ErrNotFound], an [*APIError], [ErrBadResponse], or the
//     request failure with its URL redacted.
func (s *Source) searchPlaylists(ctx context.Context, query string, limit int) ([]media.Playlist, error) {
	var found page[playlist]

	err := s.api.get(ctx, s.api.path(listQuery(limit, "q", query, "show_tracks", "false"), "playlists"), &found)
	if err != nil {
		return nil, fmt.Errorf("search SoundCloud's playlists: %w", err)
	}

	lists := make([]media.Playlist, 0, len(found.Collection))

	for i := range found.Collection[:min(len(found.Collection), limit)] {
		if playlistURN.MatchString(found.Collection[i].URN) {
			lists = append(lists, s.playlistOf(&found.Collection[i]))
		}
	}

	return lists, nil
}
