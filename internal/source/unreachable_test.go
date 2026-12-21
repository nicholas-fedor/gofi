// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestUnreachable covers the listings and the search of a server that could not be connected, which
// fail with the reason, and find nothing.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	down, ctx := Unreachable{Err: errors.New("refused")}, t.Context()

	albums, err := down.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, albums.Items)

	tracks, err := down.AlbumTracks(ctx, "al-1")
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, tracks)

	lists, err := down.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, lists.Items)

	tracks, err = down.PlaylistTracks(ctx, "pl-1")
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, tracks)

	artists, err := down.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, artists.Items)

	all, err := down.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, down.Err)
	assert.Empty(t, all.Items)

	results, err := down.Search(ctx, "mezzanine", catalog.KindAll, 5)
	require.ErrorIs(t, err, down.Err)
	assert.Equal(t, catalog.Results{}, results)
}
