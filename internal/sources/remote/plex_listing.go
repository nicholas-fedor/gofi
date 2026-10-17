// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// sectionLister asks a server for one page of a music library's items of one kind, in the
// order that kind lists in, the way the method expressions (*plex.Server).Artists and
// (*plex.Server).AllTracks do, and [albumLister] does for albums in one order.
type sectionLister func(
	server *plex.Server, ctx context.Context, sectionKey string, start, size int,
) ([]plex.Metadata, int, error)

// Artists returns one page of the artists of every music library, walked as [plexServer.walk]
// describes: each library's artists by name, and the libraries in the server's order, so a
// second library's artists follow the first's. Each artist's Ref is its rating key, which
// selects its albums through [sources.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists, with an album count of 0, and how many the
//     libraries hold together.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *plexServer) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err
	}

	listed, err := s.walk(ctx, "artists", (*plex.Server).Artists, query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err
	}

	return sources.Page[sources.Artist]{Items: listing.Convert(listed.Items, s.artist), Total: listed.Total}, nil
}

// Tracks returns one page of the tracks of every music library, walked as [plexServer.walk]
// describes: each library's tracks by album artist, album, disc and track, and the libraries
// in the server's order. Each track's Ref is its file's part key, and tracks without a file
// are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the playable tracks, and how many the libraries hold
//     together.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *plexServer) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	listed, err := s.walk(ctx, "tracks", (*plex.Server).AllTracks, query)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	return sources.Page[sources.Track]{Items: listing.Playable(listed.Items, s.track), Total: listed.Total}, nil
}

// musicSections lists the server's music libraries, renewing the token once when the server
// refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []plex.Section: the music libraries, in the server's order.
//   - error: the call failure.
func (s *plexServer) musicSections(ctx context.Context) ([]plex.Section, error) {
	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return sections, nil
}

// sectionPage returns one page of a music library's items of one kind, renewing the token once
// when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the listing timeout.
//   - kind: names the items in errors, such as albums.
//   - list: asks for the page.
//   - key: the library's key.
//   - page: the page of the library's items, whose limit is at least 1.
//
// Returns:
//   - sources.Page[plex.Metadata]: the items, none when the page starts at or past the
//     library's end, and how many the library holds.
//   - error: the call failure.
func (s *plexServer) sectionPage(
	ctx context.Context, kind string, list sectionLister, key string, page sources.ListQuery,
) (sources.Page[plex.Metadata], error) {
	listed, err := plex.WithRefresh(ctx, s, func(server *plex.Server) (sources.Page[plex.Metadata], error) {
		// A large library's first sorted listing can take the server tens of seconds to build.
		callCtx, cancel := context.WithTimeout(ctx, listTimeout)
		defer cancel()

		items, total, listErr := list(server, callCtx, key, page.Offset, page.Limit)
		if listErr != nil {
			return sources.Page[plex.Metadata]{}, fmt.Errorf("list %s: %w", kind, listErr)
		}

		return sources.Page[plex.Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return sources.Page[plex.Metadata]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return listed, nil
}

// walk returns one page of one kind of item across every music library: each library's items
// in the order that kind lists in, and the libraries in the server's order. The listing is not
// sorted across libraries.
//
// Every page walks the libraries afresh, so no layout outlives a call. It lists the libraries,
// then asks each in turn for what the page still lacks, and reads the library's count of the
// kind to find where the page starts in the next one. Once the page is full, each later
// library is still asked for one item, which reads its count, because a request for none can
// mean no limit.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - kind: names the items in errors, such as albums.
//   - list: asks for one page of a library's items.
//   - query: the page, already checked.
//
// Returns:
//   - sources.Page[plex.Metadata]: the items, and how many the libraries hold together.
//   - error: the call failure.
func (s *plexServer) walk(
	ctx context.Context, kind string, list sectionLister, query sources.ListQuery,
) (sources.Page[plex.Metadata], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return sources.Page[plex.Metadata]{}, err
	}

	page := sources.Page[plex.Metadata]{Items: nil, Total: 0}
	skip := query.Offset

	for _, section := range sections {
		want := query.Limit - len(page.Items)

		listed, listErr := s.sectionPage(ctx, kind, list, section.Key, sources.ListQuery{
			Offset: skip, Limit: max(want, 1),
		})
		if listErr != nil {
			return sources.Page[plex.Metadata]{}, listErr
		}

		// Whatever the offset still skips lies in the libraries after this one.
		skip = max(skip-listed.Total, 0)

		page.Total += listed.Total

		page.Items = append(page.Items, listing.Window(listed.Items, 0, want)...)
	}

	return page, nil
}
