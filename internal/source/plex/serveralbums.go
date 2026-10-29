// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Albums returns one page of the albums of every music library, in the order query.Sort
// names, one of [AlbumSorts]. Each library's albums come in that order. The libraries come in
// the server's order, and every page walks them afresh. So the order holds within each library
// but not across them. When query.Artist is set, the page holds that artist's albums. One call
// returns them whole and in the server's own order, so gofi sorts them itself. A random listing
// holds one sample drawn from every library. Each library gives up to a page of random albums,
// and a page of them is kept after they are shuffled together.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page, whose Artist is an artist's rating key, or "" for every album.
//
// Returns:
//   - media.Page[media.Album]: the albums, and how many the libraries hold together, how
//     many the artist has, or how many a random sample holds.
//   - error: [media.ErrBadAlbumQuery] or [media.ErrUnsupportedSort] before any call,
//     [ErrBadKey] for an artist that is not a rating key, [ErrNotFound] for an artist
//     the server does not have, or the call failure.
func (s *server) Albums(ctx context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	err := media.CheckAlbumQuery(query)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	switch {
	case media.PastSample(query):
		return media.AfterSample(), nil
	case query.Artist != "":
		return s.artistAlbums(ctx, query)
	case query.Sort == media.SortRandom:
		return s.sample(ctx, query.Limit)
	default:
		listed, walkErr := s.walk(ctx, "albums", albumLister(query.Sort), media.ListQuery{
			Offset: query.Offset, Limit: query.Limit,
		})
		if walkErr != nil {
			return media.Page[media.Album]{}, walkErr
		}

		return media.Page[media.Album]{Items: media.Convert(listed.Items, s.album), Total: listed.Total}, nil
	}
}

// artistAlbums returns one page of an artist's albums from the whole list one call returns.
// gofi sorts them in query.Sort's order.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist's rating key.
//
// Returns:
//   - media.Page[media.Album]: the albums, and how many the artist has, or how many a
//     random sample holds.
//   - error: [ErrBadKey], [ErrNotFound], or the call failure.
func (s *server) artistAlbums(
	ctx context.Context, query media.AlbumQuery,
) (media.Page[media.Album], error) {
	albums, err := s.children(ctx, query.Artist)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	return media.SortedPage(media.Convert(albums, s.played), query)
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - media.PlayedAlbum: the album, whose Ref is its rating key.
func (s *server) played(album *Metadata) media.PlayedAlbum {
	return media.PlayedAlbum{Album: s.album(album), Plays: album.ViewCount}
}

// sample returns a random sample of the albums of every music library. It asks each library
// for up to limit random albums. It shuffles them together and keeps limit of them, so a sample
// can hold albums of every library rather than only of the first. A small library's albums
// make up more of a sample than their share of every album.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - limit: the most albums the sample holds.
//
// Returns:
//   - media.Page[media.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *server) sample(ctx context.Context, limit int) (media.Page[media.Album], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	var drawn []Metadata

	for _, section := range sections {
		listed, listErr := s.sectionPage(ctx, "albums", albumLister(media.SortRandom), section.Key, media.ListQuery{
			Offset: 0, Limit: limit,
		})
		if listErr != nil {
			return media.Page[media.Album]{}, listErr
		}

		drawn = append(drawn, listed.Items...)
	}

	media.Shuffle(drawn)

	return media.Sample(media.Convert(media.Window(drawn, 0, limit), s.album)), nil
}

// albumLister returns the lister of a music library's albums in an order, for the walk across
// every music library and for one library's page.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - sectionLister: the lister.
func albumLister(sort media.AlbumSort) sectionLister {
	return func(
		server *MediaServer, ctx context.Context, sectionKey string, start, size int,
	) ([]Metadata, int, error) {
		return server.Albums(ctx, sectionKey, sort, start, size)
	}
}
