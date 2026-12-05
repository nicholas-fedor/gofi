// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// sectionLister asks a server for one page of a music library's items of one kind, in the
// order that kind lists in. The method expression (*pms.MediaServer).Artists does so for
// artists, and the album and track listers of each order do for albums and tracks.
type sectionLister func(
	server *pms.MediaServer, ctx context.Context, sectionKey string, start, size int,
) ([]pms.Metadata, int, error)

// Artists returns one page of the artists of every music library, and every page walks the
// libraries afresh. Each library's artists come by name. The libraries come in the server's
// order, so a second library's artists follow the first's. Each artist's Ref is its rating key,
// which selects its albums through [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, with an album count of 0, and how many the
//     libraries hold together.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	listed, err := s.walk(ctx, "artists", (*pms.MediaServer).Artists, query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return catalog.Page[catalog.Artist]{Items: catalog.Convert(listed.Items, s.artist), Total: listed.Total}, nil
}

// Tracks returns one page of the tracks of every music library, and every page walks the
// libraries afresh. Each library's tracks come in the query's order, either way. By artist they
// come by album artist, album, disc and track. The libraries come in the server's order. Each
// track's Ref is its rating key, and tracks without a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the playable tracks, and how many the libraries hold
//     together.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for a value that names no
//     order, or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	tracks := func(
		server *pms.MediaServer, ctx context.Context, sectionKey string, start, size int,
	) ([]pms.Metadata, int, error) {
		return server.AllTracks(ctx, sectionKey, &query, start, size)
	}

	listed, err := s.walk(ctx, "tracks", tracks, catalog.ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{Items: catalog.Playable(listed.Items, s.track), Total: listed.Total}, nil
}

// musicSections lists the server's music libraries, renewing the token once when the server
// refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []pms.Section: the music libraries, in the server's order.
//   - error: the call failure.
func (s *server) musicSections(ctx context.Context) ([]pms.Section, error) {
	sections, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err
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
//   - catalog.Page[pms.Metadata]: the items, none when the page starts at or past the
//     library's end, and how many the library holds.
//   - error: the call failure.
func (s *server) sectionPage(
	ctx context.Context, kind string, list sectionLister, key string, page catalog.ListQuery,
) (catalog.Page[pms.Metadata], error) {
	listed, err := withRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		// A large library's first sorted listing can take the server tens of seconds to build.
		callCtx, cancel := context.WithTimeout(ctx, listTimeout)
		defer cancel()

		items, total, listErr := list(server, callCtx, key, page.Offset, page.Limit)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list %s: %w", kind, listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	return listed, nil
}

// walk returns one page of one kind of item across every music library. Each library's items
// come in the order that kind lists in. The libraries come in the server's order. The listing
// is not sorted across libraries.
//
// Every page walks the libraries afresh, so no layout outlives a call. It lists the libraries,
// then asks each in turn for what the page still lacks. It reads each library's count of the
// kind to find where the page starts in the next one. Once the page is full, each later
// library is still asked for one item, which reads its count. A request for none would not do,
// because it can mean no limit.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - kind: names the items in errors, such as albums.
//   - list: asks for one page of a library's items.
//   - query: the page, already checked.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the items, and how many the libraries hold together.
//   - error: the call failure.
func (s *server) walk(
	ctx context.Context, kind string, list sectionLister, query catalog.ListQuery,
) (catalog.Page[pms.Metadata], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	page := catalog.Page[pms.Metadata]{Items: nil, Total: 0}
	skip := query.Offset

	for _, section := range sections {
		want := query.Limit - len(page.Items)

		listed, listErr := s.sectionPage(ctx, kind, list, section.Key, catalog.ListQuery{
			Offset: skip, Limit: max(want, 1),
		})
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, listErr
		}

		// Whatever the offset still skips lies in the libraries after this one.
		skip = max(skip-listed.Total, 0)

		page.Total += listed.Total

		page.Items = append(page.Items, catalog.PageItems(listed.Items, 0, want)...)
	}

	return page, nil
}
