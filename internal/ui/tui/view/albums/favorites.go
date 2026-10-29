// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// FavoriteLister lists the favorites of one source, as the favorites library does. Its calls run
// outside the update loop.
type FavoriteLister interface {
	// From returns one page of the favorites of a kind from the source with key, newest first.
	From(ctx context.Context, kind favorites.Kind, key string, query media.ListQuery) (
		media.Page[favorites.Favorite], error,
	)
}

// favoriteAlbums lists the favorite albums of one source, newest first, as the source lists its
// own albums. Each has its track count and length as the source gives its tracks.
type favoriteAlbums struct {
	// lister lists the favorites.
	lister FavoriteLister
	// browser lists the source's albums, whose tracks count each favorite album's.
	browser source.Browser
	// key is the key of the source.
	key string
}

// lookupLimit is how many favorite albums' tracks a page looks up at once, and the size of the
// channel that bounds them. A page of a slow server's albums does not wait on each in turn. The
// server is not sent the whole page at once either.
const lookupLimit = 4

// The favorite albums list as a source lists its own.
var _ source.Browser = favoriteAlbums{lister: nil, browser: nil, key: ""}

// FavoriteBrowser returns what lists the favorite albums of the source with key, for Favorites
// only.
//
// Parameters:
//   - lister: lists the favorites.
//   - browser: lists the source's albums and their tracks.
//   - key: the key of the source.
//
// Returns:
//   - source.Browser: the listing.
//
//nolint:ireturn // The view lists the favorites as it lists the source.
func FavoriteBrowser(lister FavoriteLister, browser source.Browser, key string) source.Browser {
	return favoriteAlbums{lister: lister, browser: browser, key: key}
}

// AlbumTracks returns the tracks of one of the source's albums, as the source lists them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the Ref of the album.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: the source's failure.
func (b favoriteAlbums) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	tracks, err := b.browser.AlbumTracks(ctx, album)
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
//   - media.Page[media.Album]: the albums, with how many favorite albums the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b favoriteAlbums) Albums(ctx context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	favs, err := b.lister.From(ctx, favorites.KindAlbum, b.key,
		media.ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return media.Page[media.Album]{}, fmt.Errorf("list favorite albums: %w", err)
	}

	rows := make([]media.Album, 0, len(favs.Items))

	for i := range favs.Items {
		rows = append(rows, favs.Items[i].AsAlbum())
	}

	// Each lookup holds a slot while it runs, so at most 4 run at once.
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

	return media.Page[media.Album]{Items: rows, Total: favs.Total}, nil
}

// tally gives an album the count and the length of its tracks, as the source lists them. It
// keeps the longer of its own length and theirs. An album whose tracks do not load or that has
// none keeps what it has.
//
// Parameters:
//   - ctx: bounds the request.
//   - album: the album.
func (b favoriteAlbums) tally(ctx context.Context, album *media.Album) {
	tracks, err := b.browser.AlbumTracks(ctx, album.Ref)
	if err != nil || len(tracks) == 0 {
		return
	}

	var length time.Duration

	for i := range tracks {
		length += tracks[i].Duration
	}

	album.Tracks, album.Duration = len(tracks), max(album.Duration, length)
}
