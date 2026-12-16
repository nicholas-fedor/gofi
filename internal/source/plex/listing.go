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
// order that kind lists in.
type sectionLister func(
	server *pms.MediaServer, ctx context.Context, sectionKey string, start, size int,
) ([]pms.Metadata, int, error)

// Artists returns one page of the artists of every music library, and every page walks the
// libraries afresh. Each library's artists come by name or by when the server added each, either
// way. The libraries come in the server's order, and a second library's artists follow the
// first's. Each artist's Ref is its rating key, which selects its albums through
// [catalog.AlbumQuery.Artist].
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, with an album count of 0, and how many the
//     libraries hold together.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for the album count order,
//     or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	page := catalog.ListQuery{Offset: query.Offset, Limit: query.Limit}

	listed, err := s.walk(ctx, "artists", listerOf((*pms.MediaServer).Artists, query), page)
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
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for a value that is not a
//     track order, or the call failure.
func (s *server) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	page := catalog.ListQuery{Offset: query.Offset, Limit: query.Limit}

	listed, err := s.walk(ctx, "tracks", listerOf((*pms.MediaServer).AllTracks, query), page)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return catalog.Page[catalog.Track]{Items: catalog.Playable(listed.Items, s.track), Total: listed.Total}, nil
}

// DatedTracks returns one page of the tracks of every music library, each with when the server
// added it, and every page walks the libraries afresh. Each library's tracks come by album
// artist, album, disc and track, and the libraries come in the server's order. Each track's Ref
// is its rating key, and tracks without a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the playable tracks, and how many the libraries hold
//     together. A track the server sends no time for has the zero time.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) DatedTracks(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.DatedTrack], error) {
	err := catalog.CheckListQuery(query)
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	order := catalog.TrackQuery{Offset: 0, Limit: 0, Sort: catalog.TrackArtist, Reversed: false}

	listed, err := s.walk(ctx, "tracks", listerOf((*pms.MediaServer).AllTracks, order), query)
	if err != nil {
		return catalog.Page[catalog.DatedTrack]{}, err
	}

	return catalog.Page[catalog.DatedTrack]{
		Items: catalog.PlayableDated(listed.Items, s.track, (*pms.Metadata).Added,
			func(track *pms.Metadata) string { return track.TitleSort }), Total: listed.Total,
	}, nil
}

// musicSections lists the server's music libraries, renewing the token once when the server
// refuses it. It keeps them between listings, and the pages of a listing request them once.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - []pms.Section: the music libraries, in the server's order, which the caller must not change.
//   - error: the call failure.
func (s *server) musicSections(ctx context.Context) ([]pms.Section, error) {
	//nolint:wrapcheck // withRefresh says what failed.
	return s.sections.Load(ctx, func(ctx context.Context) ([]pms.Section, error) {
		return withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Section, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return server.MusicSections(callCtx)
		})
	})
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
// Every page walks the libraries afresh, since the libraries' counts are not kept between
// calls. It lists the libraries, then requests what the page still lacks from each, one after
// another. It reads each library's count of the kind to find where the page starts in the next
// one. Once the page is full, each later library is still asked for one item, which reads its
// count. A request for none would not do, because it can mean no limit.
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

// listerOf returns the lister of a music library's items through one of the server's listings, in
// a query's order, for the walk across every music library and for one library's page.
//
// Parameters:
//   - list: the server's listing, such as (*pms.MediaServer).Albums.
//   - query: the listing's query, whose order and filters are read, and whose page is not.
//
// Returns:
//   - sectionLister: the lister.
func listerOf[Q catalog.AlbumQuery | catalog.ArtistQuery | catalog.TrackQuery](
	list func(*pms.MediaServer, context.Context, string, *Q, int, int) ([]pms.Metadata, int, error), query Q,
) sectionLister {
	return func(
		server *pms.MediaServer, ctx context.Context, sectionKey string, start, size int,
	) ([]pms.Metadata, int, error) {
		return list(server, ctx, sectionKey, &query, start, size)
	}
}
