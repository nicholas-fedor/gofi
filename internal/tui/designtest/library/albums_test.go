// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestAlbumsListings covers the Albums boards' listings: the named albums at their rows, the
// fillers around them, and the totals and counts the boards report.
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

// TestAlbumsBrowser covers the browser's pages of the listing and of an artist's albums, the
// tracks of any album, and its failures. It records every call with the error of its context.
func TestAlbumsBrowser(t *testing.T) {
	t.Parallel()

	files := &AlbumsBrowser{
		Listing: AlbumListing(source.LocalKey, 5), ByArtist: map[string][]catalog.Album{AlbumsArtist: ArtistAlbums()},
		Tracks: DetailTracks(), Total: 5, FailFrom: 4,
	}

	page, err := files.Albums(t.Context(), catalog.AlbumQuery{Offset: 1, Limit: 2})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)
	assert.Equal(t, 5, page.Total)

	page, err = files.Albums(t.Context(), catalog.AlbumQuery{Artist: AlbumsArtist, Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Len(t, page.Items, 6)
	assert.Equal(t, 6, page.Total)

	_, err = files.Albums(t.Context(), catalog.AlbumQuery{Offset: 4, Limit: 2})
	require.ErrorIs(t, err, errPageFailed, "a page from FailFrom on fails")

	tracks, err := files.AlbumTracks(t.Context(), "1")
	require.NoError(t, err)
	assert.Equal(t, DetailTracks(), tracks)
	assert.Len(t, files.Queries, 3)
	assert.Equal(t, []string{"1"}, files.Refs)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = files.Albums(ctx, catalog.AlbumQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)

	_, err = files.AlbumTracks(ctx, "1")
	require.ErrorIs(t, err, context.Canceled)

	files.Err = errBoard

	_, err = files.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, errBoard)

	_, err = files.AlbumTracks(t.Context(), "1")
	require.ErrorIs(t, err, errBoard)

	assert.Equal(t, []int{1, 0, 4, 0, 0}, files.Offsets())
	assert.Equal(t, []error{nil, nil, nil, context.Canceled, nil}, files.AlbumCtxErrs)
	assert.Equal(t, []string{"1", "1", "1"}, files.Refs)
	assert.Equal(t, []error{nil, context.Canceled, nil}, files.TrackCtxErrs)
}

// TestAlbumsBrowserFavorites covers the browser as a source's favorite albums: a page of the
// listing, each album with its added time, and the failure of the listing. A counted browser
// gives an album of the listing its own tracks, and none for an album it does not hold.
func TestAlbumsBrowserFavorites(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	files := &AlbumsBrowser{Listing: BoardAlbums(), Total: AlbumsCount, Counted: true}

	page, err := files.From(ctx, favorites.KindAlbum, source.LocalKey, catalog.ListQuery{Offset: 2, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, AlbumsCount, page.Total)
	assert.Equal(t, files.Listing[2].Title, page.Items[0].Title)
	assert.Equal(t, files.Listing[2].Added, page.Items[0].Added)

	tracks, err := files.AlbumTracks(ctx, files.Listing[2].Ref)
	require.NoError(t, err)
	assert.Len(t, tracks, files.Listing[2].Tracks)

	tracks, err = files.AlbumTracks(ctx, "no such album")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	files.Err = context.Canceled

	_, err = files.From(ctx, favorites.KindAlbum, source.LocalKey, catalog.ListQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)
}
