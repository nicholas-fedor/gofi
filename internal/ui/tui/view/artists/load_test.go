// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestArtistsAsk covers what asks a source for rows:
//   - the pagers of the artists and of an artist's albums, each asking for the page it is given
//     in its order.
//   - the command asking for the picked album's tracks with the pick it was asked for.
//
// Each failure is wrapped to say what failed.
func TestArtistsAsk(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	artists, err := artistPager(files)(t.Context(), paging.DefaultPageSize, paging.DefaultPageSize)
	require.NoError(t, err)
	assert.Equal(t, "Artist 100", artists.Items[0].Name)
	assert.Equal(t, media.ListQuery{Offset: paging.DefaultPageSize, Limit: paging.DefaultPageSize},
		files.ArtistQueries[len(files.ArtistQueries)-1])
	assert.Nil(t, artistPager(nil), "a source that cannot list its artists has no pager")

	albums, err := albumPager(files, "artist-14", media.SortYear)(t.Context(), 0, paging.DefaultPageSize)
	require.NoError(t, err)
	assert.Len(t, albums.Items, 5)
	assert.Equal(t, media.AlbumQuery{Artist: "artist-14", Offset: 0, Limit: paging.DefaultPageSize, Sort: media.SortYear},
		files.AlbumQueries[len(files.AlbumQueries)-1])

	tracks, ok := s.askTracks()().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, tracks.tracks, 11)
	assert.Equal(t, s.album.seq, tracks.seq)

	files.Err = errWindowLoad

	_, err = artistPager(files)(t.Context(), 0, paging.DefaultPageSize)
	require.ErrorIs(t, err, errWindowLoad)
	require.ErrorContains(t, err, "load artists")

	_, err = albumPager(files, "artist-14", media.SortYear)(t.Context(), 0, paging.DefaultPageSize)
	require.ErrorContains(t, err, "load albums")

	tracks, _ = s.askTracks()().(tracksMsg)
	assert.ErrorContains(t, tracks.err, "load tracks")
}

// TestArtistsAlbumOrder covers the Albums column asking for an artist's albums in the order the
// sort menu keeps for one artist's albums when the artist is picked: year by default, and an
// order chosen in its place for the next pick.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	lastSort := func() media.AlbumSort { return files.AlbumQueries[len(files.AlbumQueries)-1].Sort }

	assert.Equal(t, media.SortYear, lastSort())

	s.deps.Order = func() media.AlbumSort { return media.SortName }

	pressArtists(t, s, "left", "j")
	assert.Equal(t, media.SortName, lastSort(), "the next pick asks in the order chosen")
}

// TestArtistsAskCanceled covers the requests for a pick running under the pick's context, so a
// new pick cancels the requests of the one before it.
func TestArtistsAskCanceled(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	ask := s.askTracks()

	s.album.drop()

	tracks, ok := ask().(tracksMsg)
	require.True(t, ok)
	assert.ErrorIs(t, tracks.err, context.Canceled)
}
