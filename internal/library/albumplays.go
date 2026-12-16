// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// AlbumCounter counts the plays of a source's albums, as the history does.
type AlbumCounter interface {
	// AlbumPlays returns how many plays of each of a source's albums were counted, by album ref.
	AlbumPlays(ctx context.Context, src string) (map[string]int, error)
}

// PlayedAlbums lists a source's albums by the plays gofi counted of their tracks, the most first,
// and hands every other order to the source's own browser.
type PlayedAlbums struct {
	source.Browser

	// Counts gives the number of plays of each of the source's albums.
	Counts AlbumCounter
	// Articles returns the articles names sort without, which order albums with as many plays.
	Articles func() catalog.Articles
	// Source is the key of the source the albums come from.
	Source string
}

// everyPage is how many albums the first page holds while the most played order reads every album.
const everyPage = 500

// The played albums are a browser.
var _ source.Browser = (*PlayedAlbums)(nil)

// CountPlays makes a source also list its albums by the plays gofi counted, as the most played
// order, run either way. The order follows the year in the sort menu, as the servers' own most
// played does.
//
// Parameters:
//   - conn: the source, which keeps no play counts of its own. CountPlays changes its browser and
//     its orders.
//   - counts: counts the plays of the source's albums.
//   - articles: returns the articles names sort without.
func CountPlays(conn *source.Connection, counts AlbumCounter, articles func() catalog.Articles) {
	conn.Browser = &PlayedAlbums{Browser: conn.Browser, Counts: counts, Source: conn.Key, Articles: articles}
	conn.Sorts = withPlays(conn.Sorts)
	conn.Reversible = withPlays(conn.Reversible)
}

// Albums returns one page of the source's albums. In the most played order it reads every album
// the query's filters keep and orders them by their counted plays. Albums of as
// many plays follow by title. Every other order is the source's own.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: the source's refusal or listing failure, or the failure to count the plays.
func (p *PlayedAlbums) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	if query.Sort != catalog.SortPlays {
		return p.Browser.Albums(ctx, query) //nolint:wrapcheck // The source's own answer passes through.
	}

	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	all, err := p.every(ctx, query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	counts, err := p.Counts.AlbumPlays(ctx, p.Source)
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("count album plays: %w", err)
	}

	played := catalog.Convert(all, func(album *catalog.Album) catalog.PlayedAlbum {
		return catalog.PlayedAlbum{Album: *album, Plays: counts[album.Ref]}
	})

	return catalog.SortedPage(played, query, p.Articles())
}

// every returns every album a query's filters keep, by name. It asks for 500, then for the rest
// at once when the source says how many it holds, since each page costs the source the whole
// listing's count again.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the listing, whose artist, genre and decade apply.
//
// Returns:
//   - []catalog.Album: the albums.
//   - error: the source's listing failure.
func (p *PlayedAlbums) every(ctx context.Context, query catalog.AlbumQuery) ([]catalog.Album, error) {
	var all []catalog.Album

	page := catalog.AlbumQuery{
		Artist: query.Artist, Genre: query.Genre, Decade: query.Decade, Offset: 0, Limit: everyPage,
		Sort: catalog.SortName, Reversed: false,
	}

	for {
		got, err := p.Browser.Albums(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("list albums: %w", err)
		}

		all = append(all, got.Items...)
		if len(got.Items) < page.Limit {
			return all, nil
		}

		page.Offset += len(got.Items)

		switch {
		case got.Total == catalog.TotalUnknown:
			// The next page holds as many.
		case got.Total <= page.Offset:
			return all, nil
		default:
			page.Limit = got.Total - page.Offset
		}
	}
}

// withPlays returns album orders with the most played order after the year order, or last when
// the year order is not among them.
//
// Parameters:
//   - orders: the orders.
//
// Returns:
//   - []catalog.AlbumSort: the orders, in a new slice.
func withPlays(orders []catalog.AlbumSort) []catalog.AlbumSort {
	if slices.Contains(orders, catalog.SortPlays) {
		return slices.Clone(orders)
	}

	at := len(orders)
	if year := slices.Index(orders, catalog.SortYear); year >= 0 {
		at = year + 1
	}

	return slices.Insert(slices.Clone(orders), at, catalog.SortPlays)
}
