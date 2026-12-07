// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// trackListing names a listing of every local track in one order.
type trackListing struct {
	// sort is the order.
	sort catalog.TrackSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

// albumListing names a listing of every local album in one order.
type albumListing struct {
	// sort is the order.
	sort catalog.AlbumSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

// listings keeps the rows of the listings last asked for, as [catalog.Kept] keeps them. A track
// listing is kept as the tracks' ids and an album listing as the albums themselves. They are read
// again once the index's listing version has changed, as after a scan that changed what a listing
// shows.
type listings struct {
	// tracks holds the ids of the tracks of the track listings last asked for.
	tracks catalog.Kept[trackListing, int64]
	// albums holds the albums of the album listings last asked for.
	albums catalog.Kept[albumListing, catalog.Album]
}

// listingVersion selects the index's listing version, which every change to what a listing shows
// raises.
const listingVersion = "SELECT version FROM listing_version"

// albumPage returns one page of a listing of every album, and how many albums the listing holds.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to, which the version is read in.
//   - query: the page.
//   - read: reads every album of the listing, in its order.
//
// Returns:
//   - []catalog.Album: the page's albums, in a new slice.
//   - int: how many albums the listing holds.
//   - error: the query failure.
func (l *listings) albumPage(
	ctx context.Context, tx *sql.Tx, query *catalog.AlbumQuery, read func() ([]catalog.Album, error),
) ([]catalog.Album, int, error) {
	key := albumListing{sort: query.Sort, reversed: query.Reversed}

	return l.albums.Page(versionIn(ctx, tx), key, query.Offset, query.Limit, read)
}

// trackPage returns the ids of the tracks of one page of a track listing, and how many tracks the
// listing holds.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to, which the version and the ids are read in.
//   - query: the page.
//
// Returns:
//   - []int64: the ids of the page's tracks, in the listing's order, in a new slice.
//   - int: how many tracks the listing holds.
//   - error: the query failure.
func (l *listings) trackPage(ctx context.Context, tx *sql.Tx, query *catalog.TrackQuery) ([]int64, int, error) {
	key := trackListing{sort: query.Sort, reversed: query.Reversed}

	return l.tracks.Page(versionIn(ctx, tx), key, query.Offset, query.Limit, func() ([]int64, error) {
		ids, err := store.Rows(ctx, tx, func(rows *sql.Rows) (int64, error) {
			var id int64

			scanErr := rows.Scan(&id)
			if scanErr != nil {
				return 0, fmt.Errorf("read track id: %w", scanErr)
			}

			return id, nil
		}, "SELECT t.id FROM tracks t ORDER BY "+store.TrackOrderBy(query))
		if err != nil {
			return nil, fmt.Errorf("order tracks: %w", err)
		}

		return ids, nil
	})
}

// versionIn returns what reads the index's listing version in a read.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the read whose snapshot the version is read in.
//
// Returns:
//   - func() (int64, error): reads the version.
func versionIn(ctx context.Context, tx *sql.Tx) func() (int64, error) {
	return func() (int64, error) {
		var version int64

		err := tx.QueryRowContext(ctx, listingVersion).Scan(&version)
		if err != nil {
			return 0, fmt.Errorf("read listing version: %w", err)
		}

		return version, nil
	}
}

// tracksByID reads the tracks with ids, in the order of ids. An id the index does not hold is
// left out.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the read the tracks are read in.
//   - ids: the tracks' ids.
//
// Returns:
//   - []local.Track: the tracks.
//   - error: the query failure.
func tracksByID(ctx context.Context, tx *sql.Tx, ids []int64) ([]local.Track, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}

	//nolint:gosec // The statement holds the catalog's own columns and one placeholder per id.
	rows, err := tx.QueryContext(ctx,
		"SELECT "+trackColumns+" FROM tracks t WHERE t.id IN (?"+strings.Repeat(", ?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the listing.
	}

	found, err := collectTracks(rows)
	if err != nil {
		return nil, err
	}

	at := make(map[int64]int, len(found))
	for i := range found {
		at[found[i].ID] = i
	}

	tracks := make([]local.Track, 0, len(ids))

	for _, id := range ids {
		if i, ok := at[id]; ok {
			tracks = append(tracks, found[i])
		}
	}

	return tracks, nil
}
