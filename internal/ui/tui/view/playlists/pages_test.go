// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestAlbumOf covers the row a playlist lands as: its title, its owner in the artist's place,
// and its count and length in the album's.
func TestAlbumOf(t *testing.T) {
	t.Parallel()

	playlist := media.Playlist{
		Source: designtest.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: designtest.HMS(1, 58, 44),
	}

	assert.Equal(t, media.Album{
		Source: designtest.YouTubeKey, Ref: "PL1", Title: "Running", Artist: "nick", Tracks: 31,
		Duration: designtest.HMS(1, 58, 44),
	}, AlbumOf(&playlist))
}

// TestPlaylistPager covers the pager asking a source for one page of its playlists, which it
// gives as albums. The pager wraps the source's failure. A source that lists none gets no pager.
func TestPlaylistPager(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	pager := playlistPager(lister)

	page, err := pager(t.Context(), 10, 10)
	require.NoError(t, err)
	assert.Equal(t, 14, page.Total)
	require.Len(t, page.Items, 4, "the last page is short")
	assert.Equal(t, "Sunday Morning Jazz", page.Items[0].Title)
	assert.Equal(t, []media.ListQuery{{Offset: 10, Limit: 10}}, lister.Pages)

	lister.Err = errRefused

	_, err = pager(t.Context(), 0, 10)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "load playlists")
	assert.Nil(t, playlistPager(nil))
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
