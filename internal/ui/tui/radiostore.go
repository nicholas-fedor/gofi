// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// radioStore lists the stations the user added, from the session's store.
type radioStore struct {
	// db is the open store.
	db *store.Store
}

// radioStore lists the Radio view's stations.
var _ radioLister = radioStore{db: nil}

// Stations returns every station the store holds, by name. The store keeps only a station's
// name and stream URL, so the rest of each row is blank. A model built without a store, as the
// tests build it, lists no stations.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []radioStation: the stations.
//   - error: the query failure.
func (s radioStore) Stations(ctx context.Context) ([]radioStation, error) {
	if s.db == nil {
		return nil, nil
	}

	all, err := stations.List(ctx, s.db)
	if err != nil {
		return nil, err //nolint:wrapcheck // stations errors already say what failed.
	}

	rows := make([]radioStation, 0, len(all))
	for _, station := range all {
		rows = append(rows, radioStation{
			name: station.Name, url: station.URL, genre: "", codec: "", country: "", kbps: 0,
			decoder: radioDecoderUnknown, variable: false,
		})
	}

	return rows, nil
}
