// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestOrders covers the order a listing uses: the chosen order where the source offers it and
// recently added where it does not, recently added alone for a source that names no orders, and
// a copy of the orders offered. The artist order the Artists view lists in is the one the view
// uses for an artist's albums.
func TestOrders(t *testing.T) {
	t.Parallel()

	added := []sources.AlbumSort{sources.SortAdded}
	every, one := Artist{Ref: "", Name: ""}, Artist{Ref: "ar-1", Name: designtest.AlbumsArtist}

	// tests lists the orders offered and chosen, with the orders the menu lists and uses.
	tests := []struct {
		name                  string
		offered, want         []sources.AlbumSort
		all, artist           sources.AlbumSort
		wantAll, wantArtist   sources.AlbumSort
		samplesAll, sampleArt bool
	}{
		{
			name: "defaults", offered: localSorts(), want: localSorts(), all: sources.SortAdded,
			artist: sources.SortYear, wantAll: sources.SortAdded, wantArtist: sources.SortYear,
		},
		{
			name: "offered", offered: serverSorts(), want: serverSorts(), all: sources.SortRandom,
			artist: sources.SortPlays, wantAll: sources.SortRandom, wantArtist: sources.SortPlays, samplesAll: true,
		},
		{
			name: "not offered", offered: localSorts(), want: localSorts(), all: sources.SortRandom,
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

			o := newOrder()
			o.all, o.artist = tt.all, tt.artist
			o.offer(tt.offered)

			assert.Equal(t, tt.want, o.offered)
			assert.Equal(t, tt.wantAll, o.inUse(every))
			assert.Equal(t, tt.wantArtist, o.inUse(one))
			assert.Equal(t, tt.wantArtist, o.supported(o.artist))
			assert.Equal(t, tt.samplesAll, o.inUse(every) == sources.SortRandom)
			assert.Equal(t, tt.sampleArt, o.inUse(one) == sources.SortRandom)

			if len(tt.offered) > 0 {
				tt.offered[0] = sources.SortRandom
				assert.Equal(t, sources.SortAdded, o.offered[0], "the orders are a copy")
			}
		})
	}
}

// TestFavoritesOnlyOrder covers Favorites only listing every album of a source alone, while gofi
// keeps favorites.
func TestFavoritesOnlyOrder(t *testing.T) {
	t.Parallel()

	o := newOrder()
	o.favorites = true

	assert.True(t, o.favoritesOnly(Artist{Ref: "", Name: ""}, true))
	assert.False(t, o.favoritesOnly(Artist{Ref: "", Name: ""}, false), "gofi keeps no favorites")
	assert.False(t, o.favoritesOnly(Artist{Ref: "ar-1", Name: "Air"}, true), "one artist's albums list in an order alone")
	assert.Equal(t, sources.SortYear, o.chosen(Artist{Ref: "ar-1", Name: "Air"}))
}
