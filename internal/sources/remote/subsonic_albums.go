// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// Albums returns one page of the server's albums, in the order query.Sort names, one of
// [AlbumSorts], through the getAlbumList2 list of that order. When query.Artist is set, the
// page holds that artist's albums, which one getArtist call returns whole and in the server's
// own order, so gofi sorts them itself. A random listing holds one sample of up to 500 albums,
// the most one getAlbumList2 call returns, as [sources.SortRandom] describes. Navidrome leaves
// the albums never played out of the most played list.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page, whose Artist is an artist ID, or "" for every album.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, with the total Navidrome sends or
//     [sources.TotalUnknown], the artist's album count for an artist's albums, or the size of
//     a random sample.
//   - error: [sources.ErrBadAlbumQuery] or [sources.ErrUnsupportedSort] before any call,
//     [subsonic.ErrNotFound] for an artist the server does not have, or the call failure.
func (s *subsonicServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	err := listing.CheckAlbumQuery(query)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	if listing.PastSample(query) {
		return listing.AfterSample(), nil
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	switch {
	case query.Artist != "":
		return s.artistAlbums(ctx, query)
	case query.Sort == sources.SortRandom:
		return s.sample(ctx, query.Limit)
	default:
		return s.albumList(ctx, query)
	}
}

// albumList returns one page of the getAlbumList2 list in query.Sort's order, in as many calls
// as the server's page limit takes.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page, already checked, in an order other than the random one.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, with the total the last call reported.
//   - error: the call failure.
func (s *subsonicServer) albumList(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	page := sources.Page[sources.Album]{Items: nil, Total: sources.TotalUnknown}

	for len(page.Items) < query.Limit {
		want := min(query.Limit-len(page.Items), subsonicPage)

		albums, total, err := s.client.AlbumList(ctx, query.Sort, query.Offset+len(page.Items), want)
		if err != nil {
			return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
		}

		// The client reports an unknown total as subsonic.TotalUnknown, which has the same value.
		page.Items, page.Total = append(page.Items, listing.Convert(albums, s.album)...), total

		if len(albums) < want {
			break
		}
	}

	return page, nil
}

// artistAlbums returns one page of an artist's albums, sorted by gofi in query.Sort's order,
// from the whole list one getArtist call returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist ID.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, and how many the artist has, or how many a
//     random sample holds.
//   - error: [subsonic.ErrNotFound], or the call failure.
func (s *subsonicServer) artistAlbums(
	ctx context.Context, query sources.AlbumQuery,
) (sources.Page[sources.Album], error) {
	albums, err := s.client.Artist(ctx, query.Artist)
	if err != nil {
		return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return listing.SortedPage(listing.Convert(albums, s.played), query)
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album as the server describes it.
//
// Returns:
//   - listing.PlayedAlbum: the album, whose Ref is its ID.
func (s *subsonicServer) played(album *subsonic.Album) listing.PlayedAlbum {
	return listing.PlayedAlbum{Album: s.album(album), Plays: album.PlayCount}
}

// sample returns a random sample of the server's albums through one getAlbumList2 call, which
// returns at most 500. A second call would reshuffle and repeat albums, so a larger page holds
// 500 at most.
//
// Parameters:
//   - ctx: bounds the call.
//   - limit: the most albums the sample holds.
//
// Returns:
//   - sources.Page[sources.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *subsonicServer) sample(ctx context.Context, limit int) (sources.Page[sources.Album], error) {
	albums, _, err := s.client.AlbumList(ctx, sources.SortRandom, 0, min(limit, subsonicPage))
	if err != nil {
		return sources.Page[sources.Album]{}, err //nolint:wrapcheck // The caller names the source.
	}

	return listing.Sample(listing.Convert(albums, s.album)), nil
}
