// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"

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

// kept is the rows of one listing, in the listing's order.
type kept[Listing comparable, Row any] struct {
	// key names the listing.
	key Listing
	// rows are the listing's rows.
	rows []Row
}

// listings keeps the rows of the listings last asked for, in their order, so a page of a listing
// costs the same at any depth and in any order. A track listing is kept as the tracks' ids and an
// album listing as the albums themselves. It reads a listing again once the index's listing
// version has changed, as after a scan that changed what a listing shows.
//
// It is safe for concurrent use.
type listings struct {
	// tracks holds the ids of the tracks of the track listings last asked for, the latest first.
	tracks []kept[trackListing, int64]
	// albums holds the albums of the album listings last asked for, the latest first.
	albums []kept[albumListing, catalog.Album]
	// version is the index's listing version the kept listings were read at.
	version int64
	// mu guards the fields above.
	mu sync.Mutex
}

const (
	// keptListings is how many listings of the tracks, and of the albums, are kept at once: the
	// one in view and the one before it, so switching back to an order costs nothing.
	keptListings = 2
	// listingVersion selects the index's listing version, which every change to what a listing
	// shows raises.
	listingVersion = "SELECT version FROM listing_version"
)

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
	l.mu.Lock()
	defer l.mu.Unlock()

	err := l.sync(ctx, tx)
	if err != nil {
		return nil, 0, err
	}

	all, err := recent(&l.albums, albumListing{sort: query.Sort, reversed: query.Reversed}, read)
	if err != nil {
		return nil, 0, err
	}

	return page(all, query.Offset, query.Limit), len(all), nil
}

// sync drops the kept listings once the index's listing version is no longer the one they were
// read at.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the read whose snapshot the version is read in.
//
// Returns:
//   - error: the query failure.
func (l *listings) sync(ctx context.Context, tx *sql.Tx) error {
	var version int64

	err := tx.QueryRowContext(ctx, listingVersion).Scan(&version)
	if err != nil {
		return fmt.Errorf("read listing version: %w", err)
	}

	if version != l.version {
		l.tracks, l.albums, l.version = nil, nil, version
	}

	return nil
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
	l.mu.Lock()
	defer l.mu.Unlock()

	err := l.sync(ctx, tx)
	if err != nil {
		return nil, 0, err
	}

	all, err := recent(&l.tracks, trackListing{sort: query.Sort, reversed: query.Reversed}, func() ([]int64, error) {
		return store.Rows(ctx, tx, func(rows *sql.Rows) (int64, error) {
			var id int64

			scanErr := rows.Scan(&id)
			if scanErr != nil {
				return 0, fmt.Errorf("read track id: %w", scanErr)
			}

			return id, nil
		}, "SELECT t.id FROM tracks t ORDER BY "+trackOrderBy(query))
	})
	if err != nil {
		return nil, 0, fmt.Errorf("order tracks: %w", err)
	}

	return page(all, query.Offset, query.Limit), len(all), nil
}

// page returns a copy of the rows of one page of a listing.
//
// Parameters:
//   - all: the listing's rows.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds.
//
// Returns:
//   - []Row: the page's rows, or none for a page past the end.
func page[Row any](all []Row, offset, limit int) []Row {
	first := min(offset, len(all))

	return slices.Clone(all[first:min(first+limit, len(all))])
}

// recent returns the rows of a listing, reading them when they are not kept. The listing becomes
// the latest of the 2 kept.
//
// Parameters:
//   - held: the kept listings, the latest first.
//   - key: names the listing.
//   - read: reads the listing's rows, in its order.
//
// Returns:
//   - []Row: the listing's rows, which the caller must not change.
//   - error: read's failure.
func recent[Listing comparable, Row any](
	held *[]kept[Listing, Row], key Listing, read func() ([]Row, error),
) ([]Row, error) {
	at := slices.IndexFunc(*held, func(each kept[Listing, Row]) bool { return each.key == key })
	if at < 0 {
		rows, err := read()
		if err != nil {
			return nil, err
		}

		*held = slices.Insert(*held, 0, kept[Listing, Row]{key: key, rows: rows})
		*held = (*held)[:min(len(*held), keptListings)]

		return rows, nil
	}

	latest := (*held)[at]

	*held = slices.Insert(slices.Delete(*held, at, at+1), 0, latest)

	return latest.rows, nil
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
