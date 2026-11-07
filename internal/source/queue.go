// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumPage is how many of an artist's albums [ArtistAlbums] asks for at once.
const albumPage = 100

// AlbumItems loads an album's tracks as queue items, as [playback.QueueOf] makes them. Each item
// knows where it sits on the album.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the album's source.
//   - album: the Ref of the album.
//
// Returns:
//   - []playback.Item: the album's tracks in order.
//   - error: the failure to list the tracks.
func AlbumItems(ctx context.Context, browser Browser, album string) ([]playback.Item, error) {
	tracks, err := browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("load album: %w", err)
	}

	return playback.QueueOf(tracks), nil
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
		return browser.Albums(ctx, catalog.AlbumQuery{Artist: artist, Offset: offset, Limit: albumPage, Sort: order})
	}

	albums, err := catalog.Collect(ctx, albumPage, page)
	if err != nil {
		return nil, fmt.Errorf("load albums: %w", err)
	}

	return albums, nil
}
