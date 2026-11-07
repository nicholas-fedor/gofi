// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestListingAccessors covers what the caller reads of the listing and the detail: the source,
// the cursor, whether the detail shows and has loaded, the playlist it shows and its tracks, and
// closing it.
func TestListingAccessors(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Equal(t, accounts.YouTubeKey, r.s.SourceKey())
	assert.Equal(t, "YouTube", r.s.SourceName())
	assert.False(t, r.s.Detailed())
	assert.False(t, r.s.Loaded())
	assert.Empty(t, slices.Collect(r.s.Tracks()))

	_, ok := r.s.Opened()
	assert.False(t, ok)

	r.openAt(t, 1)

	assert.Equal(t, 1, r.s.Cursor())
	assert.True(t, r.s.Detailed())
	assert.True(t, r.s.Loaded())
	assert.Len(t, slices.Collect(r.s.Tracks()), playlists.LikedVideos)

	opened, ok := r.s.Opened()
	require.True(t, ok)
	assert.Equal(t, "Liked Videos", opened.Title)

	r.s.Close()
	assert.False(t, r.s.Detailed())
}

// TestMarked covers the keys the view asks the favorites about: none before a detail opens, then
// the detail's tracks.
func TestMarked(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	assert.Empty(t, r.s.Marked(nil))

	r.openAt(t, 1)

	keys := r.s.Marked(nil)
	require.Len(t, keys, playlists.LikedVideos)

	first := slices.Collect(r.s.Tracks())[0]
	assert.Equal(t, favorites.TrackKey(first.Source, first.Ref), keys[0])
}

// TestPlace covers the view's art and breadcrumb: none and the title alone on the listing, the
// cards' covers while the grid shows, then the detail's cover and the playlist's name after the
// title while it shows.
func TestPlace(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}
	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Nil(t, r.s.Art(area))
	assert.Equal(t, []string{Title}, r.s.Crumbs())

	_, ok := r.s.Click(ToggleZone{Grid: true})
	require.True(t, ok)
	assert.Len(t, r.s.Art(area), len(r.s.Shown(area.Width, area.Height)), "one cover per card")

	_, ok = r.s.Click(ToggleZone{Grid: false})
	require.True(t, ok)
	r.openAt(t, 1)

	opened, ok := r.s.Opened()
	require.True(t, ok)
	assert.Equal(t, []artwork.Want{detail.Art(&opened)}, r.s.Art(area))
	assert.Equal(t, []string{Title, opened.Title}, r.s.Crumbs())
}

// TestFocused covers the row under the detail's cursor that the favorite and add to playlist keys
// act on. It is a playlist's track, a favorite of Favorites with its kind, or a play of Recently
// played. A play is a station's for a station. There is none on the listing or past the loaded
// rows.
func TestFocused(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	_, ok := r.s.Focused()
	assert.False(t, ok, "the listing has no row the keys act on")

	r.openAt(t, 0)

	row, ok := r.s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Teardrop", row.Track.Title)
	assert.Nil(t, row.Favorite)
	assert.Nil(t, row.Play)

	r.s.detail.list.Pos.Cursor = playlists.LikedVideos

	_, ok = r.s.Focused()
	assert.False(t, ok, "the cursor is past the loaded rows")

	favs := builtinRig(t, 0)
	favs.s.detail.list.Pos.Cursor = 3

	row, ok = favs.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Favorite)
	assert.Equal(t, favorites.KindStation, row.Kind)
	assert.Equal(t, "SomaFM · Groove Salad", row.Favorite.Title)

	recent := builtinRig(t, 1)
	recent.s.detail.list.Pos.Cursor = 2

	row, ok = recent.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Play)
	assert.Equal(t, favorites.KindStation, row.Kind)

	recent.s.detail.list.Pos.Cursor = 1

	row, ok = recent.s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Teardrop", row.Play.Title)
}

// TestShown covers the playlists of the cards the grid shows, as it lays them out, leaving out
// the cards whose playlists are still loading.
func TestShown(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.False(t, r.s.GridOn())

	r.s.grid.Toggle(r.s.playlists)
	require.True(t, r.s.GridOn())
	assert.Nil(t, r.s.Load(), "the cards in view have loaded")

	shown := r.s.Shown(fullWidth, fullHeight)
	require.NotEmpty(t, shown)
	assert.Equal(t, "Liked Music", shown[0].Title)
	assert.LessOrEqual(t, len(shown), r.s.grid.Visible())

	r.s.playlists.Clear()
	assert.Empty(t, r.s.Shown(fullWidth, fullHeight), "the cards still loading are left out")
	assert.Equal(t, []catalog.Album{}, r.s.Shown(fullWidth, fullHeight))
}

// TestAlbumOf covers the row a playlist lands as: its title, its owner in the artist's place,
// and its count and length in the album's.
func TestAlbumOf(t *testing.T) {
	t.Parallel()

	playlist := catalog.Playlist{
		Source: accounts.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: playlists.HMS(1, 58, 44),
	}

	assert.Equal(t, catalog.Album{
		Source: accounts.YouTubeKey, Ref: "PL1", Title: "Running", Artist: "nick", Tracks: 31,
		Duration: playlists.HMS(1, 58, 44),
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
	assert.Equal(t, []catalog.ListQuery{{Offset: 10, Limit: 10}}, lister.Pages)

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
