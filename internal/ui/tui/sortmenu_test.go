// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// TestSortName covers the name of each order, as the sort menu boards list them.
func TestSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(media.AlbumSorts()))
	for _, order := range media.AlbumSorts() {
		names = append(names, sortName(order))
	}

	assert.Equal(t, []string{"Recently added", "Name", "Artist", "Year", "Most played", "Random"}, names)
	assert.Equal(t, "AlbumSort(99)", sortName(media.AlbumSort(99)))
}

// TestRandomSampleTotal covers the window holding a random listing. A later offset returns an empty
// page with an unknown total. That page never moves the total the sample at offset 0 reports,
// whichever lands first.
func TestRandomSampleTotal(t *testing.T) {
	t.Parallel()

	for _, order := range [][]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			t.Parallel()

			win := paging.NewWindow[int](paging.DefaultPageSize)
			pages := map[int]media.Page[int]{
				0: sourcePage(0, paging.DefaultPageSize, paging.DefaultPageSize),
				1: {Items: []int{}, Total: media.TotalUnknown},
			}

			for _, index := range order {
				deliver(win, index, pages[index])
			}

			length, more := win.Length()
			assert.Equal(t, paging.DefaultPageSize, length)
			assert.False(t, more)
		})
	}
}

// TestDrawSortMenuFavorites covers the sort menu while gofi keeps favorites. Favorites only shows
// below a rule across the box, which grows a row for each. One artist's albums offer no Favorites
// only and draw no rule.
func TestDrawSortMenuFavorites(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	menu := newSortMenu()
	menu.liked, menu.cursor, menu.open = true, 4, true
	albums := newBoardAlbums(t, &albumsview.Source{
		Browser: listingBrowser(source.LocalKey, 0, 0), Key: source.LocalKey, Name: localName, Sorts: local.AlbumSorts(),
	}, layout.FullMinWidth, 36)

	cv := canvas.New(24, 10, pal.Base)
	drawSortMenu(cv, &layout.Rect{Col: 0, Row: 0, Width: 24, Height: 10}, 4, albumNames(albums), &menu, pal)

	assert.Equal(t, []string{
		"                        ",
		"  ╭────────────────╮    ",
		"  │ Recently added │    ",
		"  │ Name           │    ",
		"  │ Artist         │    ",
		"  │ Year           │    ",
		"  │────────────────│    ",
		"  │ Favorites only │    ",
		"  ╰────────────────╯    ",
		"                        ",
	}, strings.Split(cv.Plain(), "\n"))

	albums.Filter(albumsview.Artist{Ref: "ar-1", Name: "Air"})
	assert.NotContains(t, albumNames(albums), favoritesOnlyCopy, "one artist's albums list in an order alone")
	assert.Equal(t, []string{trackSortLabel, favoritesOnlyCopy}, menu.trackNames())
}

// TestFavoritesOnlyAlbums covers Favorites only in the Albums tab's sort menu. Below a rule, it
// lists the active source's favorite albums alone. The sort picker names it, and the count counts
// those albums. An order chosen again lists every album.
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
// Favorites only. Favorites only lists the source's favorite tracks alone. The order lists every
// track again.
func TestFavoritesOnlyTracks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	item := playback.ItemOf(localTrack("Angel"))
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
