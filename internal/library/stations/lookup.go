// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/store"
)

var (
	// ErrNotAdded is returned for a stream URL no station the user added has, such as a station
	// played from Browse. It never names the URL, which may carry a credential.
	ErrNotAdded = refusal.New("that stream is not one of your stations")
	// ErrGone is returned for an ID no station the user keeps has, such as one a play or a
	// favorite names after the station was removed.
	ErrGone = errors.New("the station is gone")
)

// FindURL returns the station the user added with a stream URL. When several share it, it
// returns the one added first. A queue item, whose ref is its stream URL, is then told by the
// station's ID rather than its address.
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
