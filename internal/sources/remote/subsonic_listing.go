// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// Artists returns one page of the server's artists, cut from the whole index one getArtists
// call returns. The index keeps the server's order, which is by name with leading articles
// such as The ignored, so the page is not sorted again.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists, each with the album count the server sends,
//     and how many the index holds.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *subsonicServer) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	artists, err := s.client.Artists(ctx)
	if err != nil {
		return sources.Page[sources.Artist]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return sources.Page[sources.Artist]{
		Items: listing.Convert(listing.Window(artists, query.Offset, query.Limit), s.artist), Total: len(artists),
	}, nil
}

// Tracks returns one page of every song on the server, in the server's own stable order,
// through search3 calls with the query that matches everything. Only OpenSubsonic servers
// answer that query with the whole library, so the first call pings the server to find out,
// and a server without the extensions is asked for no songs. Each track's Ref is its song ID.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the playable songs as tracks, with [sources.TotalUnknown],
//     because search3 does not count its matches.
//   - error: [sources.ErrBadListQuery], [sources.ErrNoTrackListing] for a server without the OpenSubsonic
//     extensions, or the ping or call failure.
func (s *subsonicServer) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	open, err := s.listsTracks(ctx)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	if !open {
		return sources.Page[sources.Track]{}, sources.ErrNoTrackListing
	}

	return s.songs(ctx, query)
}

// listsTracks reports whether the server answers the query that matches everything with the
// whole library, which OpenSubsonic servers do. It takes what the last successful ping
// recorded, and pings the server when none has succeeded yet.
//
// Parameters:
//   - ctx: bounds the ping.
//
// Returns:
//   - bool: whether the server reports the OpenSubsonic extensions.
//   - error: the ping failure.
func (s *subsonicServer) listsTracks(ctx context.Context) (bool, error) {
	if open := s.openSubsonic.Load(); open != nil {
		return *open, nil
	}

	server, err := s.ping(ctx)
	if err != nil {
		return false, err
	}

	return server.OpenSubsonic, nil
}

// songs returns one page of every song on the server, in as many search3 calls as the
// server's page limit takes. A call that returns fewer songs than it asked for ends the
// listing.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page, already checked.
//
// Returns:
//   - sources.Page[sources.Track]: the playable songs as tracks, with [sources.TotalUnknown].
//   - error: the call failure.
func (s *subsonicServer) songs(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	page := sources.Page[sources.Track]{Items: nil, Total: sources.TotalUnknown}

	for listed := 0; listed < query.Limit; {
		want := min(query.Limit-listed, subsonicPage)

		songs, err := s.client.Songs(ctx, query.Offset+listed, want)
		if err != nil {
			return sources.Page[sources.Track]{}, err //nolint:wrapcheck // The caller names the source.
		}

		page.Items = append(page.Items, listing.Playable(songs, s.track)...)

		listed += len(songs)

		if len(songs) < want {
			break
		}
	}

	return page, nil
}
