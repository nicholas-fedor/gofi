// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// DatedTracks returns one page of every song on the server in the server's own stable order.
//
// Each has the date the server says it was created, which is when the server added it.
//
// It reads them through search3 calls with the query that matches everything. Only OpenSubsonic
// servers return the whole library for that query. The first call pings the server to find out
// whether it is one, and gofi requests no songs from a server without the extensions.
//
// Each track's Ref is its song ID.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the songs as tracks, with [catalog.TotalUnknown]
//     because search3 does not count its matches. A song the server sends no date for has the zero
//     time.
//   - error: [catalog.ErrBadListQuery], [source.ErrNoTrackListing] for a server without the
//     OpenSubsonic extensions, or the ping or call failure.
func (s *server) DatedTracks(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.DatedTrack], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	open, err := s.listsTracks(ctx)
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	if !open {
		return catalog.Page[catalog.DatedTrack]{}, source.ErrNoTrackListing
	}

	return s.songs(ctx, query)
}

// Tracks returns one page of every song on the server in the server's own stable order. It reads
// them as the listing with each song's date does, so only an OpenSubsonic server lists any.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable songs as tracks, with [catalog.TotalUnknown]
//     because search3 does not count its matches.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for any order but search3's,
//     [source.ErrNoTrackListing] for a server without the OpenSubsonic extensions, or the ping or
//     call failure.
func (s *server) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	if query.Sort != catalog.TrackArtist || query.Reversed {
		return catalog.Page[catalog.Track]{}, fmt.Errorf("%w: songs by %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	dated, err := s.DatedTracks(ctx, catalog.ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{
		Items: catalog.Playable(dated.Items, func(song *catalog.DatedTrack) (catalog.Track, bool) {
			return song.Track, !song.Unplayable
		}), Total: dated.Total,
	}, nil
}

// listsTracks reports whether the server returns the whole library for the query that matches
// everything, which OpenSubsonic servers do. It takes what the last successful ping recorded, and
// pings the server when none has succeeded yet.
//
// Parameters:
//   - ctx: bounds the ping.
//
// Returns:
//   - bool: whether the server reports the OpenSubsonic extensions.
//   - error: the ping failure.
func (s *server) listsTracks(ctx context.Context) (bool, error) {
	if open := s.openSubsonic.Load(); open != nil {
		return *open, nil
	}

	server, err := s.ping(ctx)
	if err != nil {
		return false, err
	}

	return server.OpenSubsonic, nil
}

// songs returns one page of every song on the server, in as many search3 calls as the server's page
// limit takes. A call that returns fewer songs than it asked for ends the listing.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page, already checked.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the songs as tracks, each with when the server
//     added it, and [catalog.TotalUnknown].
//   - error: the call failure.
func (s *server) songs(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.DatedTrack], error) {
	page := catalog.Page[catalog.DatedTrack]{Items: nil, Total: catalog.TotalUnknown}

	for listed := 0; listed < query.Limit; {
		want := min(query.Limit-listed, subsonicPage)

		songs, err := s.client.Songs(ctx, query.Offset+listed, want)
		if err != nil {
			return catalog.Page[catalog.DatedTrack]{}, err
		}

		page.Items = append(page.Items, catalog.Dated(songs, s.track, (*api.Song).Added,
			func(song *api.Song) string { return song.SortName })...)

		listed += len(songs)

		if len(songs) < want {
			break
		}
	}

	return page, nil
}
