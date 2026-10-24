// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Adder adds a station with the details known of it, as the Radio view's editor does.
type Adder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details Details) error
}

var (
	// ErrNoAdder is returned by [Keep] for a station it would have to add, with nothing to add it.
	ErrNoAdder = errors.New("nothing adds stations")
	// ErrNotAdded is returned for a stream URL no station the user added has, such as a station
	// played from Browse. It never names the URL, which may carry a credential.
	ErrNotAdded = errors.New("that stream is not one of your stations")
	// ErrGone is returned for an ID no station the user keeps has, such as one a play or a
	// favorite names after the station was removed.
	ErrGone = errors.New("the station is gone")
)

// FindURL returns the station the user added with a stream URL, the one added first when
// several share it, so a queue item, whose ref is its stream URL, is told by the station's ID
// rather than its address.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - rawURL: the stream URL, as the queue item holds it.
//
// Returns:
//   - Station: the station.
//   - error: [ErrNotAdded] for a URL no station has, or the query failure.
func FindURL(ctx context.Context, db *store.Store, rawURL string) (Station, error) {
	found, err := query(ctx, db, `WHERE url = ? ORDER BY id LIMIT 1`, rawURL)
	if err != nil {
		return Station{}, err
	}

	if len(found) == 0 {
		return Station{}, ErrNotAdded
	}

	return found[0], nil
}

// FindID returns the station the user added with an ID, as a play or a favorite names it.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database, or nil, which keeps no station.
//   - ref: the station's ID in decimal.
//
// Returns:
//   - Station: the station.
//   - error: [ErrGone] for an ID no station has, or the query failure.
func FindID(ctx context.Context, db *store.Store, ref string) (Station, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || db == nil {
		return Station{}, ErrGone
	}

	found, err := query(ctx, db, `WHERE id = ?`, id)
	if err != nil {
		return Station{}, err
	}

	if len(found) == 0 {
		return Station{}, ErrGone
	}

	return found[0], nil
}

// Keep returns the station the user added with a stream address, adding it first through adder
// when the stations do not hold it, as a station found in a directory and made a favorite is.
//
// Parameters:
//   - ctx: bounds the lookups and the add.
//   - db: the database.
//   - adder: adds the station, or nil.
//   - entry: the station's name and stream address.
//   - details: what the directory lists of the station.
//
// Returns:
//   - Station: the station.
//   - error: [ErrExists] for a name another station has, [ErrNoAdder] when nothing adds it, or
//     the lookup or add failure.
func Keep(ctx context.Context, db *store.Store, adder Adder, entry *Entry, details Details) (Station, error) {
	station, err := FindURL(ctx, db, entry.URL)

	switch {
	case err == nil:
		return station, nil
	case !errors.Is(err, ErrNotAdded):
		return Station{}, fmt.Errorf("find station: %w", err)
	case adder == nil:
		return Station{}, ErrNoAdder
	default:
	}

	err = adder.AddStation(ctx, entry.Name, entry.URL, details)
	if err != nil {
		return Station{}, fmt.Errorf("add station: %w", err)
	}

	station, err = FindURL(ctx, db, entry.URL)
	if err != nil {
		return Station{}, fmt.Errorf("find station: %w", err)
	}

	return station, nil
}
