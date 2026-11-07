// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Albums returns one page of the server's albums in the order query.Sort names, one of
// [AlbumSorts]. It reads the getAlbumList2 list of that order. When query.Artist is set, the
// page holds that artist's albums. One getArtist call returns them whole and in the server's
// own order, so gofi sorts them itself. A random listing holds one sample of up to 500 albums,
// as [catalog.SortRandom] describes. That is the most one getAlbumList2 call returns. Navidrome
// leaves the albums never played out of the most played list.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page, whose Artist is an artist ID, or "" for every album.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the total Navidrome sends or
//     [catalog.TotalUnknown]. For an artist's albums the total is the artist's album count. For
//     a random sample it is the sample's size.
//   - error: [catalog.ErrBadAlbumQuery] or [catalog.ErrUnsupportedSort] before any call,
//     [ErrNotFound] for an artist the server does not have, or the call failure.
func (s *server) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	if catalog.PastSample(query) {
		return catalog.AfterSample(), nil
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	switch {
	case query.Artist != "":
		return s.artistAlbums(ctx, query)
	case query.Sort == catalog.SortRandom:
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
//   - catalog.Page[catalog.Album]: the albums, with the total the last call reported.
//   - error: the call failure.
func (s *server) albumList(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	page := catalog.Page[catalog.Album]{Items: nil, Total: catalog.TotalUnknown}

	for len(page.Items) < query.Limit {
		want := min(query.Limit-len(page.Items), subsonicPage)

		albums, total, err := s.client.AlbumList(ctx, query.Sort, query.Offset+len(page.Items), want)
		if err != nil {
			return catalog.Page[catalog.Album]{}, err
		}

		// The client reports an unknown total as TotalUnknown, which has the same value.
		page.Items, page.Total = append(page.Items, catalog.Convert(albums, s.album)...), total

		if len(albums) < want {
			break
		}
	}

	return page, nil
}

// artistAlbums returns one page of an artist's albums, sorted by gofi in query.Sort's order. It
// cuts the page from the whole list one getArtist call returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist ID.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the artist has, or how many a
//     random sample holds.
//   - error: [ErrNotFound], or the call failure.
func (s *server) artistAlbums(
	ctx context.Context, query catalog.AlbumQuery,
) (catalog.Page[catalog.Album], error) {
	albums, err := s.client.Artist(ctx, query.Artist)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return catalog.SortedPage(catalog.Convert(albums, s.played), query)
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album as the server describes it.
//
// Returns:
//   - catalog.PlayedAlbum: the album, whose Ref is its ID.
func (s *server) played(album *Album) catalog.PlayedAlbum {
	return catalog.PlayedAlbum{Album: s.album(album), Plays: album.PlayCount}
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
//   - catalog.Page[catalog.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *server) sample(ctx context.Context, limit int) (catalog.Page[catalog.Album], error) {
	albums, _, err := s.client.AlbumList(ctx, catalog.SortRandom, 0, min(limit, subsonicPage))
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return catalog.Sample(catalog.Convert(albums, s.album)), nil
}
