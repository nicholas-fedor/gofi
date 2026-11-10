// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// StationFavorites tells which stations are favorites, as [favorites.Library.FavoriteStations]
// does.
type StationFavorites interface {
	// FavoriteStations reports which of the stations with ids are favorites.
	FavoriteStations(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// FavoriteStations tells which of the stations are favorites.
//
// Parameters:
//   - ctx: bounds the query.
//   - favs: the favorites, or nil to mark none.
//   - listed: the stations.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite station.
//   - error: the query failure.
func FavoriteStations(ctx context.Context, favs StationFavorites, listed []stations.Station) (map[int64]bool, error) {
	if favs == nil || len(listed) == 0 {
		return map[int64]bool{}, nil
	}

	ids := make([]int64, 0, len(listed))
	for i := range listed {
		ids = append(ids, listed[i].ID)
	}

	marked, err := favs.FavoriteStations(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	return marked, nil
}
