// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// Albums returns one page of the albums of every music library, in the order query.Sort
// names, one of [AlbumSorts]: each library's albums in that order, and the libraries in the
// server's order, walked as [plexServer.walk] describes, so the order holds within each library
// but not across them. When query.Artist is set, the page holds that artist's albums, which one
// call returns whole and in the server's own order, so gofi sorts them itself. A random
// listing holds one sample drawn from every library, as [plexServer.sample] describes.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page, whose Artist is an artist's rating key, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the libraries hold together, how
//     many the artist has, or how many a random sample holds.
//   - error: [sources.ErrBadAlbumQuery] or [sources.ErrUnsupportedSort] before any call,
//     [plex.ErrBadKey] for an artist that is not a rating key, [plex.ErrNotFound] for an artist
//     the server does not have, or the call failure.
func (s *plexServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := listing.CheckAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	switch {
	case listing.PastSample(query):
		return listing.AfterSample(), nil
	case query.Artist != "":
		return s.artistAlbums(ctx, query)
	case query.Sort == sources.SortRandom:
		return s.sample(ctx, query.Limit)
	default:
		listed, walkErr := s.walk(ctx, "albums", albumLister(query.Sort), sources.ListQuery{
			Offset: query.Offset, Limit: query.Limit,
		})
		if walkErr != nil {
			return sources.Page[sources.Album]{}, walkErr
		}

		return sources.Page[sources.Album]{Items: listing.Convert(listed.Items, s.album), Total: listed.Total}, nil
	}
}

// artistAlbums returns one page of an artist's albums, sorted by gofi in query.Sort's order,
// from the whole list one call returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist's rating key.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the artist has, or how many a
//     random sample holds.
//   - error: [plex.ErrBadKey], [plex.ErrNotFound], or the call failure.
func (s *plexServer) artistAlbums(
	ctx context.Context, query sources.AlbumQuery,
) (sources.Page[sources.Album], error) {
	albums, err := s.children(ctx, query.Artist)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	return listing.SortedPage(listing.Convert(albums, s.played), query)
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - listing.PlayedAlbum: the album, whose Ref is its rating key.
func (s *plexServer) played(album *plex.Metadata) listing.PlayedAlbum {
	return listing.PlayedAlbum{Album: s.album(album), Plays: album.ViewCount}
}

// sample returns a random sample of the albums of every music library. It asks each library
// for up to limit random albums, shuffles them together and keeps limit of them, so a sample
// can hold albums of every library rather than only of the first. A small library's albums
// make up more of a sample than their share of every album.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - limit: the most albums the sample holds.
//
// Returns:
//   - sources.Page[sources.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *plexServer) sample(ctx context.Context, limit int) (sources.Page[sources.Album], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	var drawn []plex.Metadata

	for _, section := range sections {
		listed, listErr := s.sectionPage(ctx, "albums", albumLister(sources.SortRandom), section.Key, sources.ListQuery{
			Offset: 0, Limit: limit,
		})
		if listErr != nil {
			return sources.Page[sources.Album]{}, listErr
		}

		drawn = append(drawn, listed.Items...)
	}

	listing.Shuffle(drawn)

	return listing.Sample(listing.Convert(listing.Window(drawn, 0, limit), s.album)), nil
}

// albumLister returns the lister of a music library's albums in an order, for
// [plexServer.walk] and [plexServer.sectionPage].
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - sectionLister: the lister.
func albumLister(sort sources.AlbumSort) sectionLister {
	return func(
		server *plex.Server, ctx context.Context, sectionKey string, start, size int,
	) ([]plex.Metadata, int, error) {
		return server.Albums(ctx, sectionKey, sort, start, size)
	}
}
