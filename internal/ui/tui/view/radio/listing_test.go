// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRadioListing covers what the caller reads of the view:
//   - the cursor and the station under it.
//   - a copy of the stations.
//   - whether they have loaded.
//   - the favorite stations' streams.
func TestRadioListing(t *testing.T) {
	t.Parallel()

	empty := newEmpty(t, time.Now)
	assert.False(t, empty.Loaded())

	_, ok := empty.Focused()
	assert.False(t, ok, "an empty list has no station under the cursor")
	assert.Empty(t, empty.FavoriteStreams())

	s := radioWith(t, &fakePlayer{}, 27)
	assert.True(t, s.Loaded())

	_, _ = s.Key("down")
	assert.Equal(t, 1, s.Cursor())

	focused, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, "Radio Paradise · Main Mix", focused.Name)

	listed := s.Stations()
	assert.Equal(t, boardStations(), listed)

	listed[0].Name = "changed"
	assert.Equal(t, "SomaFM · Groove Salad", s.stations[0].Name, "the caller gets a copy")

	s.stations[0].Favorite, s.stations[4].Favorite = true, true
	assert.Equal(t, map[string]bool{s.stations[0].URL: true, s.stations[4].URL: true}, s.FavoriteStreams())
}
