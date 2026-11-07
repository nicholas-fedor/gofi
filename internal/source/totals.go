// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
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
		catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortAdded})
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
