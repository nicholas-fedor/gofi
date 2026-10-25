// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestAlbumsListings covers the Albums boards' listings: the named albums at their rows, the
// fillers around them, and the totals and counts the boards report.
func TestAlbumsListings(t *testing.T) {
	t.Parallel()

	assert.Len(t, AlbumListing(ServerKey, 3), 3)
	assert.Equal(t, "Album", AlbumListing(ServerKey, 3)[2].Title)
	assert.Equal(t, "2", AlbumListing(ServerKey, 3)[2].Ref)

	loading := RowsLoadingAlbums()
	require.Len(t, loading, paging.DefaultPageSize)
	assert.Equal(t, "Tomorrow’s Harvest", loading[96].Title)

	failed := PageFailedAlbums()
	require.Len(t, failed, PageFailedLoaded)
	assert.Equal(t, "Disintegration", failed[490].Title)

	artist := ArtistAlbums()
	require.Len(t, artist, 6)
	assert.Equal(t, "Geogaddi", artist[2].Title)
	assert.Equal(t, AlbumsArtist, artist[2].Artist)
}

// TestAlbumsBrowser covers the browser's pages of the listing and of an artist's albums, the
// tracks of any album, the queries it records, and its failures.
func TestAlbumsBrowser(t *testing.T) {
	t.Parallel()

	files := &AlbumsBrowser{
		Listing: AlbumListing(sources.LocalKey, 5), ByArtist: map[string][]media.Album{AlbumsArtist: ArtistAlbums()},
		Tracks: DetailTracks(), Total: 5, FailFrom: 4,
	}

	page, err := files.Albums(t.Context(), media.AlbumQuery{Offset: 1, Limit: 2})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)
	assert.Equal(t, 5, page.Total)

	page, err = files.Albums(t.Context(), media.AlbumQuery{Artist: AlbumsArtist, Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Len(t, page.Items, 6)
	assert.Equal(t, 6, page.Total)

	_, err = files.Albums(t.Context(), media.AlbumQuery{Offset: 4, Limit: 2})
	require.ErrorIs(t, err, errPageFailed, "a page from FailFrom on fails")

	tracks, err := files.AlbumTracks(t.Context(), "1")
	require.NoError(t, err)
	assert.Equal(t, DetailTracks(), tracks)
	assert.Len(t, files.Queries, 3)
	assert.Equal(t, []string{"1"}, files.Refs)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = files.Albums(ctx, media.AlbumQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)

	_, err = files.AlbumTracks(ctx, "1")
	require.ErrorIs(t, err, context.Canceled)

	files.Err = errBoard

	_, err = files.Albums(t.Context(), media.AlbumQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, errBoard)

	_, err = files.AlbumTracks(t.Context(), "1")
	require.ErrorIs(t, err, errBoard)
}
