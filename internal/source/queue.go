// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumPage is how many of an artist's albums [ArtistItems] asks for at once.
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

// ArtistItems loads every track of an artist as queue items. It lists the artist's albums in the
// given order, a page of 100 albums at a time. It loads each album's tracks as [AlbumItems] does.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, such as the one the Albums column lists them in.
//
// Returns:
//   - []playback.Item: the artist's tracks.
//   - error: the failure to list the albums or their tracks.
func ArtistItems(
	ctx context.Context, browser Browser, artist string, order media.AlbumSort,
) ([]playback.Item, error) {
	var items []playback.Item

	for offset := 0; ; offset += albumPage {
		query := media.AlbumQuery{Artist: artist, Offset: offset, Limit: albumPage, Sort: order}

		page, err := browser.Albums(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("load albums: %w", err)
		}

		for i := range page.Items {
			tracks, err := AlbumItems(ctx, browser, page.Items[i].Ref)
			if err != nil {
				return nil, err
			}

			items = append(items, tracks...)
		}

		end := offset + len(page.Items)
		if len(page.Items) < albumPage || (page.Total >= 0 && end >= page.Total) {
			return items, nil
		}
	}
}
