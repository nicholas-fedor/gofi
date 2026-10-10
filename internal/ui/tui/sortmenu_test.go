// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// TestSortMenuOrders covers the order a listing uses: the chosen order where the source offers
// it and recently added where it does not, recently added alone for a source that names no
// orders, and a copy of the orders offered. The artist order the Artists view lists in is the
// one the Albums tab uses for an artist's albums.
func TestSortMenuOrders(t *testing.T) {
	t.Parallel()

	added := []sources.AlbumSort{sources.SortAdded}
	every, one := artistFilter{ref: "", name: ""}, artistFilter{ref: "ar-1", name: boardArtist}

	// tests lists the orders offered and chosen, with the orders the menu lists and uses.
	tests := []struct {
		name                  string
		offered, want         []sources.AlbumSort
		all, artist           sources.AlbumSort
		wantAll, wantArtist   sources.AlbumSort
		samplesAll, sampleArt bool
	}{
		{
			name: "defaults", offered: library.AlbumSorts(), want: library.AlbumSorts(), all: sources.SortAdded,
			artist: sources.SortYear, wantAll: sources.SortAdded, wantArtist: sources.SortYear,
		},
		{
			name: "offered", offered: remote.AlbumSorts(), want: remote.AlbumSorts(), all: sources.SortRandom,
			artist: sources.SortPlays, wantAll: sources.SortRandom, wantArtist: sources.SortPlays, samplesAll: true,
		},
		{
			name: "not offered", offered: library.AlbumSorts(), want: library.AlbumSorts(), all: sources.SortRandom,
			artist: sources.SortPlays, wantAll: sources.SortAdded, wantArtist: sources.SortAdded,
		},
		{
			name: "none named", offered: nil, want: added, all: sources.SortName, artist: sources.SortYear,
			wantAll: sources.SortAdded, wantArtist: sources.SortAdded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			menu := newSortMenu()
			menu.all, menu.artist = tt.all, tt.artist
			menu.offer(tt.offered)

			assert.Equal(t, tt.want, menu.orders)
			assert.Equal(t, tt.wantAll, menu.inUse(every))
			assert.Equal(t, tt.wantArtist, menu.inUse(one))
			assert.Equal(t, tt.wantArtist, menu.artistOrder())
			assert.Equal(t, tt.samplesAll, menu.samples(every))
			assert.Equal(t, tt.sampleArt, menu.samples(one))

			if len(tt.offered) > 0 {
				tt.offered[0] = sources.SortRandom
				assert.Equal(t, sources.SortAdded, menu.orders[0], "the menu keeps its own copy")
			}
		})
	}
}

// TestSortName covers the name of each order, as the sort menu boards list them.
func TestSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(remote.AlbumSorts()))
	for _, order := range remote.AlbumSorts() {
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

			win := newWindow[int](defaultPageSize)
			pages := map[int]sources.Page[int]{
				0: sourcePage(0, defaultPageSize, defaultPageSize),
				1: {Items: []int{}, Total: sources.TotalUnknown},
			}

			for _, index := range order {
				deliver(win, index, pages[index])
			}

			length, more := win.length()
			assert.Equal(t, defaultPageSize, length)
			assert.False(t, more)
		})
	}
}
