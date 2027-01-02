// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// Albums returns one page of the server's albums in the order query.Sort names.
//
// It is one of [AlbumSorts], whose getAlbumList2 list it reads.
//
// When query.Artist is set, the page has that artist's albums. One getArtist call returns them
// whole and in the server's own order, so gofi sorts them itself.
//
// A random listing is one sample of up to 500 albums, as [catalog.SortRandom] describes, the most
// one getAlbumList2 call returns. Navidrome leaves the albums never played out of the most played
// list.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - query: the page. Its Artist is an artist ID, or "" for every album.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the total Navidrome sends or
//     [catalog.TotalUnknown]. For an artist's albums the total is the artist's album count. For a
//     random sample it is the sample's size.
//   - error: [catalog.ErrBadAlbumQuery] or [catalog.ErrUnsupportedSort] before any call,
//     [api.ErrNotFound] for an artist the server does not have, or the call failure.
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

// Shelves returns the server's genre and decade listings. The decades run from this one back to the
// 1950s, because a Subsonic server lists no years, and one without albums lists none.
//
// Returns:
//   - source.Shelves: the listings.
func (s *server) Shelves() source.Shelves {
	return source.Shelves{Genres: s.genres, Decades: decades}
}

// Orders returns the orders the server lists in beyond the album orders every server offers. Those
// are the year order the other way, newest first, through getAlbumList2, and artists by name or by
// their album counts, either way.
//
// gofi sorts artists from getArtists, and lists its songs in search3's order alone.
//
// Returns:
//   - source.Orders: the orders.
func (s *server) Orders() source.Orders {
	return source.Orders{
		Reversible: []catalog.AlbumSort{catalog.SortYear},
		Artists:    []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAlbums},
		Tracks:     nil,
	}
}

// albumList returns one page of the getAlbumList2 list in query.Sort's order, in as many calls as
// the server's page limit takes.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page. It is already checked and in an order other than the random one.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the total the last call reported.
//   - error: the call failure.
func (s *server) albumList(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	page := catalog.Page[catalog.Album]{Items: nil, Total: catalog.TotalUnknown, Skipped: 0}

	for len(page.Items) < query.Limit {
		want := min(query.Limit-len(page.Items), subsonicPage)

		albums, total, err := s.client.AlbumList(ctx, &query, query.Offset+len(page.Items), want)
		if err != nil {
			return catalog.Page[catalog.Album]{}, err
		}

		page.Items, page.Total = append(page.Items, catalog.Convert(albums, s.album)...), total

		if len(albums) < want {
			break
		}
	}

	return page, nil
}

// genres lists the genres that have albums or songs, in name order. A genre is listed while the
// server counts songs for it even when it counts zero albums.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []string: the genres.
//   - error: the call failure.
func (s *server) genres(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.client.Genres(ctx)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}

	names := make([]string, 0, len(found))

	for _, genre := range found {
		if genre.Value != "" && (genre.AlbumCount > 0 || genre.SongCount > 0) {
			names = append(names, genre.Value)
		}
	}

	return catalog.SortGenres(names), nil
}

// artistAlbums returns one page of an artist's albums, sorted by gofi in query.Sort's order. It
// cuts the page from the whole list one getArtist call returns.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist ID.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the artist has, or how many a random
//     sample holds.
//   - error: [api.ErrNotFound], or the call failure.
func (s *server) artistAlbums(
	ctx context.Context, query catalog.AlbumQuery,
) (catalog.Page[catalog.Album], error) {
	albums, err := s.client.Artist(ctx, query.Artist)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	articles := s.articles()

	// The cache drops the page once the articles it was sorted with change.
	cache.While(ctx, func() bool { return slices.Equal(s.articles(), articles) })

	return catalog.SortedPage(catalog.Convert(albums, s.played), query, articles)
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album as the server describes it.
//
// Returns:
//   - catalog.PlayedAlbum: the album, whose Ref is its ID.
func (s *server) played(album *api.Album) catalog.PlayedAlbum {
	return catalog.PlayedAlbum{Album: s.album(album), Plays: album.PlayCount}
}

// sample returns a random sample of the server's albums through one getAlbumList2 call, which
// returns at most 500. A larger page also has 500 at most, because a second call would reshuffle
// and repeat albums.
//
// Parameters:
//   - ctx: bounds the call.
//   - limit: the most albums the sample has.
//
// Returns:
//   - catalog.Page[catalog.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *server) sample(ctx context.Context, limit int) (catalog.Page[catalog.Album], error) {
	random := catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 0, Sort: catalog.SortRandom, Reversed: false,
	}

	albums, _, err := s.client.AlbumList(ctx, &random, 0, min(limit, subsonicPage))
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return catalog.Sample(catalog.Convert(albums, s.album)), nil
}

// Artists returns one page of the server's artists, cut from the whole index one getArtists call
// returns.
//
// By name the index keeps the server's order, which ignores leading articles such as The, and run
// the other way it turns that order around. By album count the artists with the most albums come
// first, or the fewest run the other way, with ties in the server's name order.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, each with the album count the server sends,
//     and how many the index holds.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for the order by when each was
//     added, which getArtists does not say, or the call failure.
func (s *server) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	if query.Sort == catalog.ArtistAdded {
		return catalog.Page[catalog.Artist]{}, fmt.Errorf("%w: artists by %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	index, err := s.artists.Load(ctx, func(ctx context.Context) ([]api.Artist, error) {
		// A refresh during the call has the index asked for again, which takes a timeout of its own.
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return s.client.Artists(callCtx)
	})
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err //nolint:wrapcheck // The api client says what failed.
	}

	// The sort works on a copy, since every page reads the kept index.
	artists := slices.Clone(index)
	sortArtists(artists, &query)

	return catalog.Page[catalog.Artist]{
		Items: catalog.Convert(catalog.PageItems(artists, query.Offset, query.Limit), s.artist),
		Total: len(artists), Skipped: 0,
	}, nil
}

// decades lists the decades from this one back to the 1950s, newest first, each by its first year.
//
// Returns:
//   - []int: the decades.
//   - error: always nil.
func decades(context.Context) ([]int, error) {
	this := catalog.DecadeOf(time.Now().Year())

	listed := make([]int, 0, (this-oldestDecade)/catalog.DecadeYears+1)
	for decade := this; decade >= oldestDecade; decade -= catalog.DecadeYears {
		listed = append(listed, decade)
	}

	return listed, nil
}

// sortArtists puts the server's artists in a query's order, either way, in place, from the server's
// name order. By album count the sort is stable, so ties keep that order.
//
// Parameters:
//   - artists: the artists, in the server's name order.
//   - query: the listing. Its order and direction are read by name or by album count.
func sortArtists(artists []api.Artist, query *catalog.ArtistQuery) {
	switch {
	case query.Sort == catalog.ArtistAlbums && query.Reversed:
		slices.SortStableFunc(artists, func(a, b api.Artist) int { return cmp.Compare(a.AlbumCount, b.AlbumCount) })
	case query.Sort == catalog.ArtistAlbums:
		slices.SortStableFunc(artists, func(a, b api.Artist) int { return cmp.Compare(b.AlbumCount, a.AlbumCount) })
	case query.Reversed:
		slices.Reverse(artists)
	default:
		// By name the server's order stands.
	}
}
