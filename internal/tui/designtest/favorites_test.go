// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestFavorites covers the board favorites. The current item of a board is a favorite under its
// own source and ref, and another key is not. Nothing current holds none. No stream is a favorite
// station.
func TestFavorites(t *testing.T) {
	t.Parallel()

	st := State()
	item, ok := st.CurrentItem()
	require.True(t, ok)

	favs := FavoritesOf(&st)

	fav, err := favs.Current(t.Context(), &item, favorites.KindTrack)
	require.NoError(t, err)

	found, err := favs.Is(t.Context(), []favorites.Key{fav.Key(), favorites.TrackKey("local", "other")})
	require.NoError(t, err)
	assert.Equal(t, map[favorites.Key]bool{fav.Key(): true}, found)

	current, err := favs.CurrentIs(t.Context(), &item)
	require.NoError(t, err)
	assert.True(t, current)

	assert.Empty(t, FavoritesOf(&playback.State{}).Keys)

	streams, err := favs.Streams(t.Context(), []string{"https://groove.example"})
	require.NoError(t, err)
	assert.Empty(t, streams)
}
