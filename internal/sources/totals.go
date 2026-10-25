// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/media"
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

// CountListings counts the albums of a source, and its artists and tracks where its browser
// lists them, with one row asked of each listing, which reports its size.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the source's browser.
//
// Returns:
//   - Totals: the listings' sizes.
//   - error: the failure to count one of them.
func CountListings(ctx context.Context, browser Browser) (Totals, error) {
	totals := Totals{Albums: media.TotalUnknown, Artists: media.TotalUnknown, Tracks: media.TotalUnknown}

	albums, err := browser.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: media.SortAdded})
	if err != nil {
		return Totals{}, fmt.Errorf("count albums: %w", err)
	}

	totals.Albums = albums.Total

	first := media.ListQuery{Offset: 0, Limit: 1}

	if lister, ok := browser.(ArtistBrowser); ok {
		artists, err := lister.Artists(ctx, first)
		if err != nil {
			return Totals{}, fmt.Errorf("count artists: %w", err)
		}

		totals.Artists = artists.Total
	}

	if lister, ok := browser.(TrackBrowser); ok {
		tracks, err := lister.Tracks(ctx, first)
		if err != nil {
			return Totals{}, fmt.Errorf("count tracks: %w", err)
		}

		totals.Tracks = tracks.Total
	}

	return totals, nil
}
