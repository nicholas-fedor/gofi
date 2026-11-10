// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// stationFavoritesFake marks the stations whose IDs it holds, or fails with err.
type stationFavoritesFake struct {
	// err fails every call when set.
	err error
	// held are the IDs of the favorite stations.
	held map[int64]bool
	// asked are the IDs of the last call.
	asked []int64
}

// errStations is the failure of a fake that is down.
var errStations = errors.New("stations unreadable")

// The fake marks the favorite stations.
var _ StationFavorites = (*stationFavoritesFake)(nil)

// FavoriteStations reports which of the stations with ids the fake holds.
//
// Parameters:
//   - _: unused.
//   - ids: the stations' IDs.
//
// Returns:
//   - map[int64]bool: true for each held ID.
//   - error: f.err.
func (f *stationFavoritesFake) FavoriteStations(_ context.Context, ids []int64) (map[int64]bool, error) {
	f.asked = ids

	if f.err != nil {
		return nil, f.err
	}

	marked := map[int64]bool{}

	for _, id := range ids {
		if f.held[id] {
			marked[id] = true
		}
	}

	return marked, nil
}

// TestFavoriteStations covers which stations are favorites: every listed station is asked about
// at once, none is asked without favorites or stations, and a failure is wrapped.
func TestFavoriteStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	listed := []stations.Station{{ID: 3, Name: "FIP"}, {ID: 7, Name: "KEXP 90.3"}}
	favs := &stationFavoritesFake{err: nil, held: map[int64]bool{7: true}, asked: nil}

	marked, err := FavoriteStations(ctx, favs, listed)
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{7: true}, marked)
	assert.Equal(t, []int64{3, 7}, favs.asked)

	marked, err = FavoriteStations(ctx, nil, listed)
	require.NoError(t, err)
	assert.Empty(t, marked, "no favorites mark none")

	favs.asked = nil

	marked, err = FavoriteStations(ctx, favs, nil)
	require.NoError(t, err)
	assert.Empty(t, marked)
	assert.Nil(t, favs.asked, "no stations ask nothing")

	favs.err = errStations

	_, err = FavoriteStations(ctx, favs, listed)
	require.ErrorIs(t, err, errStations)
	require.ErrorContains(t, err, "find favorite stations")
}
