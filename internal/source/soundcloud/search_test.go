// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// TestSearch covers a search of both kinds within the limit. It finds the tracks SoundCloud lets
// the account play or preview, with the preview's availability remembered. It also finds the
// playlists.
func TestSearch(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	found, err := src.Search(t.Context(), "label", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"Teaser", "Sealed"}, titles(found.Tracks), "the blocked track is left out")
	assert.Empty(t, found.Playlists)
	assert.Empty(t, found.Artists)
	assert.Empty(t, found.Albums)

	found, err = src.Search(t.Context(), "night", catalog.KindAll, 1)
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive"}, titles(found.Tracks))
	require.Len(t, found.Playlists, 1)
	assert.Equal(t, "Late Night", found.Playlists[0].Title)

	found, err = src.Search(t.Context(), "  ", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Empty(t, found.Tracks)
}

// TestSearchKind covers a search narrowed to one kind, which asks SoundCloud for that kind alone,
// and the kinds SoundCloud does not have, which ask nothing.
func TestSearchKind(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	tracks, err := src.Search(t.Context(), "drive", catalog.KindTracks, 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive"}, titles(tracks.Tracks))
	assert.Empty(t, tracks.Playlists)
	assert.NotContains(t, fake.Calls(), "GET /playlists")

	lists, err := src.Search(t.Context(), "road", catalog.KindPlaylists, 10)
	require.NoError(t, err)
	require.Len(t, lists.Playlists, 1)
	assert.Empty(t, lists.Tracks)

	asked := len(fake.Calls())

	for _, kind := range []catalog.Kind{catalog.KindArtists, catalog.KindAlbums} {
		none, kindErr := src.Search(t.Context(), "road", kind, 10)
		require.NoError(t, kindErr)
		assert.Empty(t, none.Tracks)
	}

	none, err := src.Search(t.Context(), "", catalog.KindTracks, 10)
	require.NoError(t, err)
	assert.Empty(t, none.Tracks)
	assert.Len(t, fake.Calls(), asked)

	all, err := src.Search(t.Context(), "road", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Len(t, all.Playlists, 1)
}

// TestSearchLimited covers a search SoundCloud refuses with HTTP 429, which says the app is
// limited for now.
func TestSearchLimited(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{RateLimited: true})
	src, _ := connected(t, fake)

	_, err := src.Search(t.Context(), "night", catalog.KindAll, 10)
	require.ErrorIs(t, err, soundcloudkind.ErrRateLimited)

	_, err = src.Search(t.Context(), "night", catalog.KindTracks, 10)
	require.ErrorIs(t, err, soundcloudkind.ErrRateLimited)
}
