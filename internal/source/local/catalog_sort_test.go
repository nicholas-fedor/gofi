// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAlbumSorts covers the orders the local catalog offers, in menu order, and each call
// returning its own slice.
func TestAlbumSorts(t *testing.T) {
	t.Parallel()

	sorts := AlbumSorts()
	assert.Equal(t, []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear,
	}, sorts)

	sorts[0] = catalog.SortRandom
	assert.Equal(t, catalog.SortAdded, AlbumSorts()[0])
}

// TestCatalogAlbumsSorted covers every order the catalog supports over the whole listing, one
// artist's albums and a page cut from the middle. Names ignore ASCII case, so THE BOOK sorts
// among the Ts. The album without an artist files first by artist. A year is an album's latest,
// so Mezzanine's bonus disc puts it at 2019. Demos, without a year, comes first.
func TestCatalogAlbumsSorted(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each query, the titles of the page it should return and the listing's total.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to ask for.
		query catalog.AlbumQuery
		// want lists the titles of the page, in order.
		want []string
		// total is the size of the whole listing.
		total int
	}{
		{
			name:  "added",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortAdded},
			want: []string{
				"Mezzanine", "Blue Lines", "Protection", "THE BOOK", "First Love", "Homogenic", "Demos",
			},
			total: 7,
		},
		{
			name:  "name",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortName},
			want: []string{
				"Blue Lines", "Demos", "First Love", "Homogenic", "Mezzanine", "Protection", "THE BOOK",
			},
			total: 7,
		},
		{
			name:  "artist",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortArtist},
			want: []string{
				"Demos", "Homogenic", "Blue Lines", "Mezzanine", "Protection", "THE BOOK", "First Love",
			},
			total: 7,
		},
		{
			name:  "year",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortYear},
			want: []string{
				"Demos", "Blue Lines", "Protection", "Homogenic", "First Love", "Mezzanine", "THE BOOK",
			},
			total: 7,
		},
		{
			name:  "name page",
			query: catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 3, Sort: catalog.SortName},
			want:  []string{"First Love", "Homogenic", "Mezzanine"},
			total: 7,
		},
		{
			name:  "year past the end",
			query: catalog.AlbumQuery{Artist: "", Offset: 7, Limit: 3, Sort: catalog.SortYear},
			want:  nil,
			total: 7,
		},
		{
			name:  "artist added",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortAdded},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 3,
		},
		{
			name:  "artist name",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortName},
			want:  []string{"Blue Lines", "Mezzanine", "Protection"},
			total: 3,
		},
		{
			name:  "artist artist",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortArtist},
			want:  []string{"Blue Lines", "Mezzanine", "Protection"},
			total: 3,
		},
		{
			name:  "artist year",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortYear},
			want:  []string{"Blue Lines", "Protection", "Mezzanine"},
			total: 3,
		},
		{
			name:  "artist year page",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 1, Limit: 1, Sort: catalog.SortYear},
			want:  []string{"Protection"},
			total: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, albumTitles(page.Items))
			assert.Equal(t, tt.total, page.Total)

			want := catalogAlbums()
			for _, album := range page.Items {
				assert.Equal(t, want[album.Title], album)
			}
		})
	}
}

// TestCatalogAlbumsUnsupportedSort covers refusing the orders the index cannot list in: play
// counts and a random order. It also covers a value that names no order. Each is refused with
// or without an artist.
func TestCatalogAlbumsUnsupportedSort(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	for _, sort := range []catalog.AlbumSort{catalog.SortPlays, catalog.SortRandom, catalog.AlbumSort(99)} {
		for _, artist := range []string{"", "Massive Attack"} {
			t.Run(sort.String()+"/"+artist, func(t *testing.T) {
				t.Parallel()

				page, err := lib.Albums(t.Context(), catalog.AlbumQuery{
					Artist: artist, Offset: 0, Limit: 10, Sort: sort,
				})
				require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
				assert.Empty(t, page.Items)
			})
		}
	}
}

// TestAlbumOrderBy covers each supported order ending with the stable album order, and the
// refusal naming the order it cannot list in.
func TestAlbumOrderBy(t *testing.T) {
	t.Parallel()

	for _, sort := range AlbumSorts() {
		order, err := albumOrderBy(sort)
		require.NoError(t, err, sort.String())
		assert.Contains(t, order, artistOrder, sort.String())
	}

	_, err := albumOrderBy(catalog.SortPlays)
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.ErrorContains(t, err, "plays")
}
