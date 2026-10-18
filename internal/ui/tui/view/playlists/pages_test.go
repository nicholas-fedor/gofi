// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestAlbumOf covers the row a playlist lands as: its title, its owner in the artist's place,
// and its count and length in the album's.
func TestAlbumOf(t *testing.T) {
	t.Parallel()

	playlist := sources.Playlist{
		Source: designtest.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: designtest.HMS(1, 58, 44),
	}

	assert.Equal(t, sources.Album{
		Source: designtest.YouTubeKey, Ref: "PL1", Title: "Running", Artist: "nick", Tracks: 31,
		Duration: designtest.HMS(1, 58, 44),
	}, AlbumOf(&playlist))
}

// TestAskPlaylists covers the command asking a source for one page of its playlists under the
// context it is given, and delivering them as albums with the generation, the source and the
// index, or the wrapped error.
func TestAskPlaylists(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	query := sources.ListQuery{Offset: 10, Limit: 10}

	msg, ok := askPlaylists(t.Context(), 7, lister, designtest.YouTubeKey, 1, query)().(pageMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(7), msg.gen)
	assert.Equal(t, designtest.YouTubeKey, msg.key)
	assert.Equal(t, 1, msg.index)
	assert.Equal(t, 14, msg.page.Total)
	require.Len(t, msg.page.Items, 4, "the last page is short")
	assert.Equal(t, "Sunday Morning Jazz", msg.page.Items[0].Title)
	assert.Equal(t, []sources.ListQuery{query}, lister.Pages)

	lister.Err = errRefused

	msg, ok = askPlaylists(t.Context(), 7, lister, designtest.YouTubeKey, 0, query)().(pageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
	assert.Empty(t, msg.page.Items)
}

// TestKeepRow covers the open detail taking its playlist's row as a new listing gives it, and
// keeping its row while the listing does not hold the playlist.
func TestKeepRow(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	r.s.keepRow()

	opened, _ := r.s.Opened()
	assert.Equal(t, "Liked Music", opened.Title)

	r.s.detail.album.Ref = "PLgone"
	r.s.detail.album.Title = "Gone"
	r.s.keepRow()

	opened, _ = r.s.Opened()
	assert.Equal(t, "Gone", opened.Title, "a playlist the listing does not hold keeps its row")

	r.s.Close()
	r.s.keepRow()
	assert.False(t, r.s.Detailed())
}
