// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// TestSortName covers the name of each order, as the sort menu boards list them.
func TestSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(listing.AlbumSorts()))
	for _, order := range listing.AlbumSorts() {
		names = append(names, sortName(order))
	}

	assert.Equal(t, []string{"Recently added", "Name", "Artist", "Year", "Most played", "Random"}, names)
	assert.Equal(t, "AlbumSort(99)", sortName(sources.AlbumSort(99)))
}

// TestRandomSampleTotal covers the window holding a random listing: the empty page a later
// offset returns, with an unknown total, never moves the total the sample at offset 0 reports,
// whichever lands first.
func TestRandomSampleTotal(t *testing.T) {
	t.Parallel()

	for _, order := range [][]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			t.Parallel()

			win := paging.NewWindow[int](paging.DefaultPageSize)
			pages := map[int]sources.Page[int]{
				0: sourcePage(0, paging.DefaultPageSize, paging.DefaultPageSize),
				1: {Items: []int{}, Total: sources.TotalUnknown},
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

// TestDrawSortMenuFavorites covers the sort menu while gofi keeps favorites: Favorites only
// below a rule across the box, which grows a row for each, and one artist's albums, which offer
// no Favorites only and draw no rule.
func TestDrawSortMenuFavorites(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	menu := newSortMenu()
	menu.liked, menu.cursor, menu.open = true, 4, true
	albums := newBoardAlbums(t, &albumsview.Source{
		Browser: listingBrowser(sources.LocalKey, 0, 0), Key: sources.LocalKey, Name: localName, Sorts: local.AlbumSorts(),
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
