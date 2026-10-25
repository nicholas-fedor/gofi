// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// AlbumBrowser lists the favorite albums of one source, newest first, as the source lists its own
// albums, each with its track count and length as the source gives its tracks.
type AlbumBrowser struct {
	// lib keeps the favorites.
	lib *Library
	// browser lists the source's albums, whose tracks count each favorite album's.
	browser sources.Browser
	// key is the key of the source.
	key string
}

// TrackBrowser lists the favorite tracks of one source, newest first, as the source lists its own
// tracks.
type TrackBrowser struct {
	// lib keeps the favorites.
	lib *Library
	// key is the key of the source.
	key string
}

// The favorites list albums and tracks as a source lists its own.
var (
	_ sources.Browser      = AlbumBrowser{lib: nil, browser: nil, key: ""}
	_ sources.TrackBrowser = TrackBrowser{lib: nil, key: ""}
)

// NewAlbumBrowser returns what lists the favorite albums of the source with key.
//
// Parameters:
//   - lib: the favorites.
//   - browser: lists the source's albums and their tracks.
//   - key: the key of the source.
//
// Returns:
//   - AlbumBrowser: the listing.
func NewAlbumBrowser(lib *Library, browser sources.Browser, key string) AlbumBrowser {
	return AlbumBrowser{lib: lib, browser: browser, key: key}
}

// NewTrackBrowser returns what lists the favorite tracks of the source with key.
//
// Parameters:
//   - lib: the favorites.
//   - key: the key of the source.
//
// Returns:
//   - TrackBrowser: the listing.
func NewTrackBrowser(lib *Library, key string) TrackBrowser {
	return TrackBrowser{lib: lib, key: key}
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
func (b AlbumBrowser) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	tracks, err := b.browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("list album: %w", err)
	}

	return tracks, nil
}

// Albums returns one page of the source's favorite albums, newest first, each with the count and
// the length of its tracks once they load. An album whose tracks do not load keeps what its
// favorite knows of it. The query's artist and order do not apply.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return.
//
// Returns:
//   - media.Page[media.Album]: the albums, with how many favorite albums the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b AlbumBrowser) Albums(ctx context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	favs, err := b.lib.From(ctx, KindAlbum, b.key)
	if err != nil {
		return media.Page[media.Album]{}, err
	}

	page := pageOf(favs, query.Offset, query.Limit)
	rows := make([]media.Album, 0, len(page))

	for i := range page {
		album := page[i].AsAlbum()

		tracks, tracksErr := b.browser.AlbumTracks(ctx, album.Ref)
		if tracksErr == nil && len(tracks) > 0 {
			var length time.Duration

			for j := range tracks {
				length += tracks[j].Duration
			}

			album.Tracks, album.Duration = len(tracks), max(album.Duration, length)
		}

		rows = append(rows, album)
	}

	return media.Page[media.Album]{Items: rows, Total: len(favs)}, nil
}

// Tracks returns one page of the source's favorite tracks, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return.
//
// Returns:
//   - media.Page[media.Track]: the tracks, with how many favorite tracks the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b TrackBrowser) Tracks(ctx context.Context, query media.ListQuery) (media.Page[media.Track], error) {
	favs, err := b.lib.From(ctx, KindTrack, b.key)
	if err != nil {
		return media.Page[media.Track]{}, err
	}

	page := pageOf(favs, query.Offset, query.Limit)
	rows := make([]media.Track, 0, len(page))

	for i := range page {
		rows = append(rows, page[i].AsTrack())
	}

	return media.Page[media.Track]{Items: rows, Total: len(favs)}, nil
}

// From returns the favorites of a kind from one source, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - kind: the kind.
//   - key: the key of the source.
//
// Returns:
//   - []Favorite: the favorites.
//   - error: the query failure.
func (l *Library) From(ctx context.Context, kind Kind, key string) ([]Favorite, error) {
	page, err := l.List(ctx, kind, media.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	found := make([]Favorite, 0, len(page.Items))

	for i := range page.Items {
		if page.Items[i].Source == key {
			found = append(found, page.Items[i])
		}
	}

	return found, nil
}

// pageOf returns one page of a listing held whole.
//
// Parameters:
//   - all: the listing.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds, or 0 or less for every row from the offset.
//
// Returns:
//   - []T: the page, which shares all's rows.
func pageOf[T any](all []T, offset, limit int) []T {
	start := min(max(offset, 0), len(all))
	end := len(all)

	if limit > 0 {
		end = min(start+limit, end)
	}

	return all[start:end]
}
