// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
)

// TestPlaylists covers a page of the server's audio playlists with their total. Each playlist
// has the fields gofi lists. It also covers a page past the end.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	key, composite := plextest.Playlist("3")

	lists, total, err := server.Playlists(t.Context(), 0, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, lists, 1)
	assert.Equal(t, key, string(lists[0].RatingKey))
	assert.Equal(t, "Playlist 3", lists[0].Title)
	assert.Equal(t, 5, lists[0].LeafCount)
	assert.Equal(t, composite, lists[0].Art())

	lists, total, err = server.Playlists(t.Context(), 5, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Empty(t, lists)
}

// TestPlaylistItems covers a playlist's entries in playlist order, page by page. The entries
// come with their files as listings carry them. It also covers an empty playlist.
func TestPlaylistItems(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	entries, total, err := server.PlaylistItems(t.Context(), full, 0, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Equal(t, []string{"333", "332"}, keysOf(entries))

	_, ok := entries[0].File()
	assert.True(t, ok)

	entries, _, err = server.PlaylistItems(t.Context(), full, 4, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"390"}, keysOf(entries))

	_, ok = entries[0].File()
	assert.False(t, ok)

	entries, total, err = server.PlaylistItems(t.Context(), empty, 0, 2)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, entries)
}

// TestPlaylistFailures covers the refusals before any request: a key that is not a Plex key
// and a page of none. It also covers a playlist the server does not have.
func TestPlaylistFailures(t *testing.T) {
	t.Parallel()

	_, _, err := refusingServer(t).PlaylistItems(t.Context(), "../93", 0, 1)
	require.ErrorIs(t, err, ErrBadKey)

	_, _, err = refusingServer(t).PlaylistItems(t.Context(), "93", 0, 0)
	require.ErrorIs(t, err, ErrBadPage)

	_, _, err = refusingServer(t).Playlists(t.Context(), -1, 1)
	require.ErrorIs(t, err, ErrBadPage)

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))

	_, _, err = server.PlaylistItems(t.Context(), "95", 0, 1)
	require.ErrorIs(t, err, ErrNotFound)
}

// TestMetadataArt covers a playlist's image: its own poster before the composite, and none.
func TestMetadataArt(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/library/metadata/9/thumb/1", (&Metadata{
		Thumb:     "/library/metadata/9/thumb/1",
		Composite: "/playlists/9/composite/1",
	}).Art())
	assert.Equal(t, "/playlists/9/composite/1", (&Metadata{Composite: "/playlists/9/composite/1"}).Art())
	assert.Empty(t, (&Metadata{}).Art())
}
