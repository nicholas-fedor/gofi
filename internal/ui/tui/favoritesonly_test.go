// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestFavoriteAlbums covers the listing of Favorites only on the Albums tab: the source's favorite
// albums alone, newest first, page by page, each with its tracks' count and length as its source
// gives them, or what its favorite knows when they do not load.
func TestFavoriteAlbums(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()

	for _, album := range r.files.listing[:3] {
		r.favor(t, favorites.FromAlbum(&album))
	}

	r.favor(t, favorites.FromAlbum(&sources.Album{Source: "navidrome:3", Ref: "al-9", Title: "Elsewhere"}))

	listing := favoriteAlbums{lib: r.favs, browser: r.files, key: sources.LocalKey}

	page, err := listing.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "another source's favorite is left out")
	require.Len(t, page.Items, 1)
	assert.Equal(t, r.files.listing[1].Title, page.Items[0].Title)
	assert.Equal(t, len(designtest.DetailTracks()), page.Items[0].Tracks)

	tracks, err := listing.AlbumTracks(t.Context(), "al")
	require.NoError(t, err)
	assert.Len(t, tracks, len(designtest.DetailTracks()))

	r.files.err = errors.New("offline")

	page, err = listing.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, r.files.listing[2].Duration, page.Items[0].Duration, "an album whose tracks do not load keeps its own")
	assert.Zero(t, page.Items[0].Tracks)

	_, err = listing.AlbumTracks(t.Context(), "al")
	require.Error(t, err)

	require.NoError(t, r.db.Close())

	_, err = listing.Albums(t.Context(), sources.AlbumQuery{})
	require.Error(t, err)

	_, err = favoriteTracks{lib: r.favs, key: sources.LocalKey}.Tracks(t.Context(), sources.ListQuery{})
	require.Error(t, err)
}

// TestFavoritesOnlyAlbums covers Favorites only in the Albums tab's sort menu: below a rule, it
// lists the active source's favorite albums alone, which the sort picker names and the count
// counts, and an order chosen again lists every album.
func TestFavoritesOnlyAlbums(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.favor(t, favorites.FromAlbum(&r.files.listing[3]))

	r.key(t, keymap.SortMenu)
	require.True(t, r.m.view.sort.open)
	assert.Contains(t, plainFrame(r.m), "│ "+favoritesOnlyCopy+" │")

	for range r.m.view.albums.Orders() {
		r.key(t, keymap.Down)
	}

	r.key(t, keymap.Enter)

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop], "╭─ Albums 1 ")
	assert.Contains(t, rows[fullTop], "sort "+favoritesOnlyCopy+" ▾")
	assert.Contains(t, rows[fullTop+3], "* "+r.files.listing[3].Title)

	r.key(t, keymap.SortMenu)
	assert.Equal(t, len(r.m.view.albums.Orders()), r.m.view.sort.cursor, "the menu opens on Favorites only")
	r.key(t, keymap.Enter)
	assert.Nil(t, r.m.view.albums.ListFavorites(), "Favorites only lists the favorites already")

	r.key(t, keymap.SortMenu)
	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.albums.FavoritesOnly())
	assert.Contains(t, splitFrame(r.m)[fullTop], "╭─ Albums 1,046 ")
}

// TestFavoritesOnlyTracks covers the Tracks view's sort menu, which lists its one order and
// Favorites only, which lists the source's favorite tracks alone, and the order, which lists every
// track again.
func TestFavoritesOnlyTracks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	item := localTrack("Angel").Item()
	r.favor(t, favoriteTrackOf(t, &item))

	r.key(t, "3")
	r.key(t, keymap.SortMenu)
	require.True(t, r.m.view.sort.open)
	assert.Equal(t, []string{trackSortLabel, favoritesOnlyCopy}, r.m.sortNames())

	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	assert.True(t, r.m.view.tracks.FavoritesOnly())
	assert.Contains(t, plainFrame(r.m), "Angel")
	assert.Contains(t, splitFrame(r.m)[fullTop], "sort "+favoritesOnlyCopy+" ▾")

	r.key(t, keymap.SortMenu)
	assert.Equal(t, 1, r.m.view.sort.cursor)
	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.tracks.FavoritesOnly())
	assert.Nil(t, r.m.view.tracks.ListEvery(r.m.tracksSource()), "every track lists already")

	r.m.opts.Favorites = nil
	r.m.view.tracks = newTracksView(r.m)
	assert.Nil(t, r.m.view.tracks.ListFavorites(r.m.tracksSource()), "gofi keeps no favorites")
	assert.Nil(t, r.m.sortChosen(len(r.m.view.albums.Orders())+1+len(r.m.view.albums.Orders())))
}

// TestPageOf covers one page of a listing held whole: from its offset up to its limit, every row
// from the offset with no limit, and none past the end.
func TestPageOf(t *testing.T) {
	t.Parallel()

	all := []int{1, 2, 3, 4}

	assert.Equal(t, []int{2, 3}, pageOf(all, 1, 2))
	assert.Equal(t, []int{3, 4}, pageOf(all, 2, 0))
	assert.Empty(t, pageOf(all, 9, 2))
	assert.Equal(t, []int{1}, pageOf(all, -1, 1))
}
