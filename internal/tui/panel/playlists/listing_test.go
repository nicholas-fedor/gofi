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
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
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
	assert.Equal(t, []artwork.Want{widget.Art(&opened)}, r.s.Art(area))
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

	pointDetail(t, r, playlists.LikedVideos)

	_, ok = r.s.Focused()
	assert.False(t, ok, "the cursor is past the loaded rows")

	favs := builtinRig(t, 0)
	pointDetail(t, favs, 3)

	row, ok = favs.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Favorite)
	assert.Equal(t, favorites.KindStation, row.Kind)
	assert.Equal(t, "SomaFM · Groove Salad", row.Favorite.Title)

	recent := builtinRig(t, 1)
	pointDetail(t, recent, 2)

	row, ok = recent.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Play)
	assert.Equal(t, favorites.KindStation, row.Kind)

	pointDetail(t, recent, 1)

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
// gives as albums, in the order it was made for. The pager wraps the source's failure. A source that lists none gets no pager.
func TestPlaylistPager(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	pager := playlistPager(lister, catalog.PlaylistName)

	page, err := pager(t.Context(), 10, 10)
	require.NoError(t, err)
	assert.Equal(t, 14, page.Total)
	require.Len(t, page.Items, 4, "the last page is short")
	assert.Equal(t, "Sunday Morning Jazz", page.Items[0].Title)
	assert.Equal(t, []catalog.PlaylistQuery{{Offset: 10, Limit: 10, Sort: catalog.PlaylistName}}, lister.Pages)

	lister.Err = errRefused

	_, err = pager(t.Context(), 0, 10)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "load playlists")
	assert.Nil(t, playlistPager(nil, catalog.PlaylistName))
}

// TestKeepRow covers the open detail taking its playlist's row as a new listing gives it, and
// keeping its row while the listing does not hold the playlist.
func TestKeepRow(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	r.s.keepRow()

	opened, _ := r.s.Opened()
	assert.Equal(t, "Liked Music", opened.Title)

	gone := r.s.detail.Album()
	gone.Ref, gone.Title = "PLgone", "Gone"
	r.s.detail.SetAlbum(&gone)
	r.s.keepRow()

	opened, _ = r.s.Opened()
	assert.Equal(t, "Gone", opened.Title, "a playlist the listing does not hold keeps its row")

	r.s.Close()
	r.s.keepRow()
	assert.False(t, r.s.Detailed())
}

// lastSort returns the order a lister was last asked for.
func lastSort(t *testing.T, lister *playlists.PlaylistLister) catalog.PlaylistSort {
	t.Helper()

	require.NotEmpty(t, lister.Pages)

	return lister.Pages[len(lister.Pages)-1].Sort
}

// TestSortMenu covers the sort side of the Playlists view's pickers:
//   - the menu offers the orders the listed source offers, each by its name. The count's entry
//     takes the count column's title, Tracks or Videos.
//   - a choice lists the source again from the top in the order chosen, in a new generation that
//     drops the pages of the order before. The order in use lists nothing again.
//   - a source that does not offer the order chosen lists in its default. One that offers it
//     lists in it, and the choice stays for the session.
//   - the menu offers nothing while the playlist detail shows, which leaves ctrl+o to the TUI.
func TestSortMenu(t *testing.T) {
	t.Parallel()

	own, tube := ownLister(), youtubeLister()
	ownSrc, tubeSrc := ownSource(own), youtubeSource(tube)
	ownSrc.Sorts = []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}
	tubeSrc.Sorts = []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks}

	r := newRig(t, ownLibrary(), ownSrc, tubeSrc)
	r.open(t)

	menu := sorts{state: r.s}
	assert.Equal(t, []string{"Recently added", "Name", "Recently changed", "Tracks"}, menu.Names())
	assert.Equal(t, 0, menu.InUse(), "the default first")
	assert.Zero(t, menu.Rule())
	assert.Equal(t, catalog.PlaylistAdded, lastSort(t, own))

	_, before := r.s.generation()

	r.s.playlists.Point(3)
	settle(t, r.s, menu.Sort(2))
	assert.Equal(t, catalog.PlaylistChanged, lastSort(t, own))
	assert.Equal(t, 2, menu.InUse())
	assert.Equal(t, 0, r.s.Cursor(), "from the top")

	_, after := r.s.generation()
	require.Greater(t, after, before, "the order lists in a new generation")

	listed, _ := r.s.playlists.Length()
	stale := catalog.Page[catalog.Album]{Items: []catalog.Album{{Ref: "stale", Title: "Stale"}}, Total: 99}

	cmd, ok := r.s.Update(pageMsg{Err: nil, Key: source.PlaylistsKey, Page: stale, Index: 0, Gen: before})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	length, _ := r.s.playlists.Length()
	assert.Equal(t, listed, length, "a page of the order before is dropped")
	assert.Nil(t, menu.Sort(2), "the order in use lists nothing again")
	assert.Nil(t, menu.Sort(9), "no such entry")

	settle(t, r.s, r.s.Choose(accounts.YouTubeKey))
	assert.Equal(t, []string{"Source order", "Name", "Videos"}, menu.Names())
	assert.Equal(t, catalog.PlaylistSourceOrder, lastSort(t, tube), "YouTube lists in its default")
	assert.Equal(t, 0, menu.InUse())

	settle(t, r.s, menu.Sort(1))
	assert.Equal(t, catalog.PlaylistName, lastSort(t, tube))

	settle(t, r.s, r.s.Choose(source.PlaylistsKey))
	assert.Equal(t, catalog.PlaylistName, lastSort(t, own), "the choice stays for the session")
	assert.Equal(t, 1, menu.InUse())

	r.openAt(t, 2)
	assert.Nil(t, menu.Names(), "nothing to offer over the detail")

	_, took := r.s.Key(keymap.SortMenu, "")
	assert.False(t, took, "the detail leaves ctrl+o to the TUI")
	assert.False(t, r.s.Menu())
}
