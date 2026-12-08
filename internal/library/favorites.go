// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// FavoriteLister lists the favorites of one source, as [favorites.Library.From] does.
type FavoriteLister interface {
	// From returns one page of the favorites of a kind from the source with key, newest first.
	From(ctx context.Context, kind favorites.Kind, key string, query catalog.ListQuery) (
		catalog.Page[favorites.Favorite], error,
	)
}

// FavoriteAlbums lists the favorite albums of one source, newest first, as the source lists its
// own albums. Each has its track count and length as the source gives its tracks.
type FavoriteAlbums struct {
	// Lister lists the favorites.
	Lister FavoriteLister
	// Browser lists the source's albums, whose tracks count each favorite album's.
	Browser source.Browser
	// Key is the key of the source.
	Key string
}

// StationFavorites tells which stations are favorites, as [favorites.Library.FavoriteStations]
// does.
type StationFavorites interface {
	// FavoriteStations reports which of the stations with ids are favorites.
	FavoriteStations(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// lookupLimit is how many favorite albums' tracks a page looks up at once, and the size of the
// channel that bounds them. A page of a slow server's albums does not wait on one album after
// another. The server is not sent the whole page at once either.
const lookupLimit = 4

// The favorite albums list as a source lists its own.
var _ source.Browser = FavoriteAlbums{Lister: nil, Browser: nil, Key: ""}

// AlbumTracks returns the tracks of one of the source's albums, as the source lists them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the source's failure.
func (b FavoriteAlbums) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	tracks, err := b.Browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("list album: %w", err)
	}

	return tracks, nil
}

// Albums returns one page of the source's favorite albums, newest first. Each has the count and
// the length of its tracks once they load. The page's albums are looked up at once, at most 4 at
// a time. An album whose tracks do not load keeps what its favorite knows of it. The query's
// artist and order do not apply.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with how many favorite albums the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b FavoriteAlbums) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	favs, err := b.Lister.From(ctx, favorites.KindAlbum, b.Key,
		catalog.ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list favorite albums: %w", err)
	}

	rows := make([]catalog.Album, 0, len(favs.Items))

	for i := range favs.Items {
		rows = append(rows, favs.Items[i].AsAlbum())
	}

	// Each lookup takes a slot for as long as it runs, so at most 4 run at once.
	slots := make(chan struct{}, lookupLimit)

	var lookups sync.WaitGroup

	for i := range rows {
		lookups.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()

			b.tally(ctx, &rows[i])
		})
	}

	lookups.Wait()

	return catalog.Page[catalog.Album]{Items: rows, Total: favs.Total}, nil
}

// tally gives an album the count and the length of its tracks, as the source lists them. It
// keeps the longer of its own length and theirs. An album whose tracks do not load or that has
// none keeps what it has.
//
// Parameters:
//   - ctx: bounds the request.
//   - album: the album.
func (b FavoriteAlbums) tally(ctx context.Context, album *catalog.Album) {
	tracks, err := b.Browser.AlbumTracks(ctx, album.Ref)
	if err != nil || len(tracks) == 0 {
		return
	}

	var length time.Duration

	for i := range tracks {
		length += tracks[i].Duration
	}

	album.Tracks, album.Duration = len(tracks), max(album.Duration, length)
}

// FavoriteStations tells which of the stations are favorites.
//
// Parameters:
//   - ctx: bounds the query.
//   - favs: the favorites, or nil to mark none.
//   - listed: the stations.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite station.
//   - error: the query failure.
func FavoriteStations(ctx context.Context, favs StationFavorites, listed []stations.Station) (map[int64]bool, error) {
	if favs == nil || len(listed) == 0 {
		return map[int64]bool{}, nil
	}

	ids := make([]int64, 0, len(listed))
	for i := range listed {
		ids = append(ids, listed[i].ID)
	}

	marked, err := favs.FavoriteStations(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	return marked, nil
}
