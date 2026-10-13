// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrNotAdded is returned for a stream URL no station the user added has, such as a station
// played from Browse. It never names the URL, which may carry a credential.
var ErrNotAdded = errors.New("that stream is not one of your stations")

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
