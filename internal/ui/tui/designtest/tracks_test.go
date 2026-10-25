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

// TestTracksBrowser covers the Tracks board's listing: a full first page with Reckoner under the
// board's cursor, the reported total, the offsets the browser records, and its failures.
func TestTracksBrowser(t *testing.T) {
	t.Parallel()

	files := &TracksBrowser{Browser: nil, Err: nil, Listing: BoardTracks(), Queries: nil, Total: TracksTotal}

	page, err := files.Tracks(t.Context(), media.ListQuery{Offset: 0, Limit: paging.DefaultPageSize})
	require.NoError(t, err)
	require.Len(t, page.Items, paging.DefaultPageSize)
	assert.Equal(t, "Reckoner", page.Items[TracksCursor].Title)
	assert.Equal(t, TracksTotal, page.Total)

	_, err = files.Tracks(t.Context(), media.ListQuery{Offset: paging.DefaultPageSize, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []int{0, paging.DefaultPageSize}, files.Offsets())

	files.Err = errBoard
	_, err = files.Tracks(t.Context(), media.ListQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, errBoard)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = files.Tracks(ctx, media.ListQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, context.Canceled)

	st := TracksPlayback()
	item, ok := st.NowPlaying()
	require.True(t, ok)
	assert.Equal(t, page.Items[0].Ref, item.Ref)
	assert.Equal(t, "track:3", TrackListing(sources.LocalKey, 4)[3].Ref)
}
