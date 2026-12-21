// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestTracksBrowser covers the Tracks board's listing, with a full first page with Reckoner under
// the board's cursor, the reported total, the offsets the browser records, and its failures.
func TestTracksBrowser(t *testing.T) {
	t.Parallel()

	files := &TracksBrowser{Browser: nil, Err: nil, Listing: BoardTracks(), Queries: nil, Total: TracksTotal}

	page, err := files.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: catalog.DefaultPageSize})
	require.NoError(t, err)
	require.Len(t, page.Items, catalog.DefaultPageSize)
	assert.Equal(t, "Reckoner", page.Items[TracksCursor].Title)
	assert.Equal(t, TracksTotal, page.Total)

	_, err = files.Tracks(t.Context(), catalog.TrackQuery{Offset: catalog.DefaultPageSize, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []int{0, catalog.DefaultPageSize}, files.Offsets())

	files.Err = errBoard
	_, err = files.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, errBoard)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = files.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)

	st := TracksPlayback()
	item, ok := st.NowPlaying()
	require.True(t, ok)
	assert.Equal(t, page.Items[0].Ref, item.Ref)
	assert.Equal(t, "track:3", TrackListing(source.LocalKey, 4)[3].Ref)
}

// TestTracksBrowserFavorites covers the browser as a source's favorite tracks. It gives a page of
// the listing as favorites, recorded as a query, and the failure of the listing.
func TestTracksBrowserFavorites(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	files := &TracksBrowser{Browser: nil, Err: nil, Listing: BoardTracks(), Queries: nil, Total: TracksTotal}

	page, err := files.From(ctx, favorites.KindTrack, source.LocalKey, catalog.ListQuery{Offset: TracksCursor, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, TracksTotal, page.Total)
	assert.Equal(t, files.Listing[TracksCursor].Title, page.Items[0].Title)
	assert.Equal(t, []int{TracksCursor}, files.Offsets())

	files.Err = context.Canceled

	_, err = files.From(ctx, favorites.KindTrack, source.LocalKey, catalog.ListQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)
}

// TestLocalTrack covers a local track of the tests. It is a five-minute track of the local files on
// Massive Attack's Mezzanine, whose ref is its title's path.
func TestLocalTrack(t *testing.T) {
	t.Parallel()

	track := LocalTrack("Angel")

	assert.Equal(t, source.LocalKey, track.Source)
	assert.Equal(t, "/music/Angel.flac", track.Ref)
	assert.Equal(t, "Angel", track.Title)
	assert.Equal(t, "Massive Attack", track.Artist)
	assert.Equal(t, "Mezzanine", track.Album)
	assert.Equal(t, "Massive Attack\x1fMezzanine", track.AlbumRef)
	assert.Equal(t, 5*time.Minute, track.Duration)
}
