// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// errBoard is the failure a test sets on a board's browser.
var errBoard = errors.New("refused")

// TestArtistsBoard covers the Artists board's listing, with its artists padded to the board's
// count, Massive Attack's albums, Mezzanine's tracks, and the queries the browser records.
func TestArtistsBoard(t *testing.T) {
	t.Parallel()

	files := ArtistsBoard()

	page, err := files.Artists(t.Context(), catalog.ArtistQuery{Offset: ArtistsArtistRow, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, "Massive Attack", page.Items[0].Name)
	assert.Equal(t, ArtistsCount, page.Total)

	albums, err := files.Albums(t.Context(), catalog.AlbumQuery{Artist: page.Items[0].Ref, Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, albums.Items, 5)
	assert.Equal(t, "Mezzanine", albums.Items[ArtistsAlbumRow].Title)

	tracks, err := files.AlbumTracks(t.Context(), albums.Items[ArtistsAlbumRow].Ref)
	require.NoError(t, err)
	assert.Equal(t, MezzanineTracks(), tracks)

	assert.Len(t, files.ArtistQueries, 1)
	assert.Len(t, files.AlbumQueries, 1)
	assert.Equal(t, []string{"album-2"}, files.TrackRefs)

	st := ArtistsPlayback()
	item, ok := st.NowPlaying()
	require.True(t, ok)
	assert.Equal(t, tracks[5].Ref, item.Ref)
}

// TestArtistsBrowserFails covers the browser failing every call with its error, and with the
// context's once it ends.
func TestArtistsBrowserFails(t *testing.T) {
	t.Parallel()

	files := ArtistsBoard()
	files.Err = errBoard

	_, err := files.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, errBoard)
	_, err = files.Albums(t.Context(), catalog.AlbumQuery{})
	require.ErrorIs(t, err, errBoard)
	_, err = files.AlbumTracks(t.Context(), "album-2")
	require.ErrorIs(t, err, errBoard)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = files.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)
	_, err = files.Albums(ctx, catalog.AlbumQuery{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = files.AlbumTracks(ctx, "album-2")
	require.ErrorIs(t, err, context.Canceled)
}
