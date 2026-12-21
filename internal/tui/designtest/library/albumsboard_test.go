// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestBoardAlbums covers the local albums of the Albums boards. The albums the boards name come
// first with their genres, track counts, and added times. The rest pad the list to the boards'
// count.
func TestBoardAlbums(t *testing.T) {
	t.Parallel()

	albums := BoardAlbums()
	require.Len(t, albums, AlbumsCount)

	moon := albums[AlbumsCursor]
	assert.Equal(t, "Moon Safari", moon.Title)
	assert.Equal(t, "Downtempo", moon.Genre)
	assert.Equal(t, 10, moon.Tracks)
	assert.Equal(t, BoardNow().Add(-daysAgo(0)-35*time.Hour), moon.Added)
	assert.Equal(t, "Album", albums[AlbumsCount-1].Title)
}

// TestAlbumsListings covers the Albums boards' listings, with the albums the boards name at their
// rows, the fillers around them, and the totals and counts the boards report.
func TestAlbumsListings(t *testing.T) {
	t.Parallel()

	assert.Len(t, AlbumListing(designtest.ServerKey, 3), 3)
	assert.Equal(t, "Album", AlbumListing(designtest.ServerKey, 3)[2].Title)
	assert.Equal(t, "2", AlbumListing(designtest.ServerKey, 3)[2].Ref)

	loading := RowsLoadingAlbums()
	require.Len(t, loading, catalog.DefaultPageSize)
	assert.Equal(t, "Tomorrow’s Harvest", loading[96].Title)

	failed := PageFailedAlbums()
	require.Len(t, failed, PageFailedLoaded)
	assert.Equal(t, "Disintegration", failed[490].Title)

	artist := ArtistAlbums()
	require.Len(t, artist, 6)
	assert.Equal(t, "Geogaddi", artist[2].Title)
	assert.Equal(t, AlbumsArtist, artist[2].Artist)
}
