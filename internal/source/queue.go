// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Totals are how many albums, artists and tracks a source's listings hold. Each is
// [TotalUnknown] when the source does not list that kind or does not report the listing's size.
type Totals struct {
	// Albums is how many albums the source lists.
	Albums int
	// Artists is how many artists the source lists.
	Artists int
	// Tracks is how many tracks the source lists.
	Tracks int
}

// albumPage is how many of an artist's albums [ArtistAlbums] asks for at once.
const albumPage = 100

// AlbumItems loads an album's tracks as queue items, as [queue.Of] makes them. Each item
// knows where it sits on the album.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the album's source.
//   - album: the Ref of the album.
//
// Returns:
//   - []queue.Item: the album's tracks in order.
//   - error: the failure to list the tracks.
func AlbumItems(ctx context.Context, browser Browser, album string) ([]queue.Item, error) {
	tracks, err := browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("load album: %w", err)
	}

	return queue.Of(tracks), nil
}

// ArtistAlbums lists every album of an artist in the given order, a page of 100 albums at a
// time, as [catalog.Collect] reads a listing.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, such as the one the Albums column lists them in.
//
// Returns:
//   - []catalog.Album: the artist's albums, in order.
//   - error: the failure to list them.
func ArtistAlbums(
	ctx context.Context, browser Browser, artist string, order catalog.AlbumSort,
) ([]catalog.Album, error) {
	page := func(ctx context.Context, offset int) (catalog.Page[catalog.Album], error) {
		return browser.Albums(ctx, catalog.AlbumQuery{
			Artist: artist, Genre: "", Decade: 0, Offset: offset, Limit: albumPage, Sort: order,
		})
	}

	albums, err := catalog.Collect(ctx, albumPage, page)
	if err != nil {
		return nil, fmt.Errorf("load albums: %w", err)
	}

	return albums, nil
}

// CountListings counts the albums of a source, and its artists and tracks where its connection
// lists them. It asks one row of each listing, which reports its size.
//
// Parameters:
//   - ctx: bounds the requests.
//   - conn: the source's connection, whose Browser lists its albums.
//
// Returns:
//   - Totals: the listings' sizes.
//   - error: the failure to count one of them.
func CountListings(ctx context.Context, conn *Connection) (Totals, error) {
	totals := Totals{Albums: catalog.TotalUnknown, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}

	albums, err := conn.Browser.Albums(ctx,
		catalog.AlbumQuery{Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortAdded})
	if err != nil {
		return Totals{}, fmt.Errorf("count albums: %w", err)
	}

	totals.Albums = albums.Total

	first := catalog.ListQuery{Offset: 0, Limit: 1}

	if conn.Artists != nil {
		artists, err := conn.Artists.Artists(ctx, first)
		if err != nil {
			return Totals{}, fmt.Errorf("count artists: %w", err)
		}

		totals.Artists = artists.Total
	}

	if conn.Tracks != nil {
		tracks, err := conn.Tracks.Tracks(ctx, first)
		if err != nil {
			return Totals{}, fmt.Errorf("count tracks: %w", err)
		}

		totals.Tracks = tracks.Total
	}

	return totals, nil
}
