// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"slices"
	"sync"
)

// keptRows is the rows of one listing, in the listing's order.
type keptRows[Listing comparable, Row any] struct {
	// key names the listing.
	key Listing
	// rows are the listing's rows.
	rows []Row
}

// Kept keeps the rows of the listings a backend was last asked for, each in its order, so a page of
// a listing costs the same at any depth and in any order.
//
// It reads a listing again once the version of what the listings are read from differs, and keeps
// nothing as its zero value.
//
// It is safe for concurrent use.
type Kept[Version, Listing comparable, Row any] struct {
	// held holds the listings last asked for, the latest first.
	held []keptRows[Listing, Row]
	// version is the version the held listings were read at.
	version Version
	// mu guards the fields above.
	mu sync.Mutex
}

// keptListings is how many listings are kept at once. It keeps the one in view and the one before
// it, so switching back to an order costs nothing.
const keptListings = 2

// Page returns a copy of the rows of one page of a listing, and how many rows the listing holds.
//
// It reads the version first, in the caller's read of the backend, and drops the kept listings when
// the version is not the one they were read at. A listing that is not among them is read whole and
// becomes the latest of the 2 kept.
//
// Parameters:
//   - version: reads the version of what the listings are read from, such as a counter every change
//     to them raises. No two states of it share a version.
//   - key: names the listing.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page has.
//   - read: reads every row of the listing, in its order.
//
// Returns:
//   - []Row: the page's rows, or none for a page past the end.
//   - int: how many rows the listing holds.
//   - error: the failure of version or read.
func (k *Kept[Version, Listing, Row]) Page(
	version func() (Version, error), key Listing, offset, limit int, read func() ([]Row, error),
) ([]Row, int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	current, err := version()
	if err != nil {
		return nil, 0, err
	}

	if current != k.version {
		k.held, k.version = nil, current
	}

	all, err := k.rows(key, read)
	if err != nil {
		return nil, 0, err
	}

	first := min(max(offset, 0), len(all))

	return slices.Clone(all[first:min(first+max(limit, 0), len(all))]), len(all), nil
}

// rows returns the rows of a listing, reading them when they are not kept. The listing becomes the
// latest of the kept ones.
//
// Parameters:
//   - key: names the listing.
//   - read: reads every row of the listing, in its order.
//
// Returns:
//   - []Row: the listing's rows.
//   - error: read's failure.
func (k *Kept[Version, Listing, Row]) rows(key Listing, read func() ([]Row, error)) ([]Row, error) {
	at := slices.IndexFunc(k.held, func(each keptRows[Listing, Row]) bool { return each.key == key })
	if at < 0 {
		rows, err := read()
		if err != nil {
			return nil, err
		}

		k.held = slices.Insert(k.held, 0, keptRows[Listing, Row]{key: key, rows: rows})
		k.held = k.held[:min(len(k.held), keptListings)]

		return rows, nil
	}

	latest := k.held[at]

	k.held = slices.Insert(slices.Delete(k.held, at, at+1), 0, latest)

	return latest.rows, nil
}
