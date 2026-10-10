// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// artistDiscography returns an artist's albums as a server might send them whole, in an order
// of its own: by ID. Their dates, years, names and play counts each give a different order, and
// two albums tie on everything but their ID.
//
// Returns:
//   - []playedAlbum: the albums.
func artistDiscography() []playedAlbum {
	day := func(n int) time.Time { return time.Date(2024, time.May, n, 10, 0, 0, 0, time.UTC) }

	return []playedAlbum{
		{album: sources.Album{Ref: "a1", Title: "Mezzanine", Artist: "Massive Attack", Added: day(3), Year: 1998}, plays: 9},
		{album: sources.Album{Ref: "a2", Title: "blue Lines", Artist: "Massive Attack", Added: day(1), Year: 1991}, plays: 0},
		{album: sources.Album{Ref: "a3", Title: "Heligoland", Artist: "Massive Attack", Added: day(5), Year: 2010}, plays: 3},
		{album: sources.Album{Ref: "a4", Title: "Collected", Artist: "massive attack", Added: day(4), Year: 0}, plays: 3},
		{album: sources.Album{Ref: "a5", Title: "Collected", Artist: "massive attack", Added: day(4), Year: 0}, plays: 3},
	}
}

// TestAlbumSorts covers the orders every server kind offers, in menu order, and each call
// returning its own slice.
func TestAlbumSorts(t *testing.T) {
	t.Parallel()

	sorts := AlbumSorts()
	assert.Equal(t, []sources.AlbumSort{
		sources.SortAdded, sources.SortName, sources.SortArtist, sources.SortYear, sources.SortPlays,
		sources.SortRandom,
	}, sorts)

	sorts[0] = sources.SortRandom
	assert.Equal(t, sources.SortAdded, AlbumSorts()[0])
}

// TestSortedPage covers the orders gofi applies to a listing a server sends whole: newest
// first, by name ignoring case, by artist and then name, by year oldest first with albums
// without a year first, and by play count most first. Albums that tie on everything else keep
// the order of their refs, so pages cut from the listing stay stable. Each page counts the
// whole listing.
func TestSortedPage(t *testing.T) {
	t.Parallel()

	// tests lists each order and page and the refs it should hold.
	tests := []struct {
		// name names the case.
		name string
		// want are the refs on the page.
		want []string
		// query is the page.
		query sources.AlbumQuery
	}{
		{
			name:  "added",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: sources.SortAdded},
			want:  []string{"a3", "a4", "a5", "a1", "a2"},
		},
		{
			name:  "name",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: sources.SortName},
			want:  []string{"a2", "a4", "a5", "a3", "a1"},
		},
		{
			name:  "artist",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: sources.SortArtist},
			want:  []string{"a2", "a3", "a1", "a4", "a5"},
		},
		{
			name:  "year",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: sources.SortYear},
			want:  []string{"a4", "a5", "a2", "a1", "a3"},
		},
		{
			name:  "plays",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: sources.SortPlays},
			want:  []string{"a1", "a4", "a5", "a3", "a2"},
		},
		{
			name:  "page",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 1, Limit: 2, Sort: sources.SortYear},
			want:  []string{"a5", "a2"},
		},
		{
			name:  "past the end",
			query: sources.AlbumQuery{Artist: "ar1", Offset: 5, Limit: 2, Sort: sources.SortName},
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := sortedPage(artistDiscography(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 5, page.Total)
		})
	}
}

// TestSortedPageRandom covers a random order of a whole listing: one sample of up to the
// limit, holding each album at most once, and counting only itself.
func TestSortedPageRandom(t *testing.T) {
	t.Parallel()

	every := []string{"a1", "a2", "a3", "a4", "a5"}

	page, err := sortedPage(artistDiscography(), sources.AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 3, Sort: sources.SortRandom,
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, 3, page.Total)
	assert.Subset(t, every, refs(page.Items))
	assert.ElementsMatch(t, refs(page.Items), uniq(refs(page.Items)))

	whole, err := sortedPage(artistDiscography(), sources.AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 50, Sort: sources.SortRandom,
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, every, refs(whole.Items))
	assert.Equal(t, 5, whole.Total)
}

// TestSortedPageUnknownSort covers refusing a value that names no order.
func TestSortedPageUnknownSort(t *testing.T) {
	t.Parallel()

	page, err := sortedPage(artistDiscography(), sources.AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 3, Sort: sources.AlbumSort(99),
	})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
	assert.Empty(t, page.Items)

	_, err = albumCompare(sources.SortRandom)
	require.ErrorIs(t, err, sources.ErrUnsupportedSort, "the random order shuffles rather than compares")
}

// TestPastSample covers which pages lie past the one sample of a random listing, and the empty
// page with an unknown total that answers them.
func TestPastSample(t *testing.T) {
	t.Parallel()

	assert.False(t, pastSample(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortRandom}))
	assert.True(t, pastSample(sources.AlbumQuery{Artist: "", Offset: 1, Limit: 5, Sort: sources.SortRandom}))
	assert.True(t, pastSample(sources.AlbumQuery{Artist: "ar1", Offset: 50, Limit: 5, Sort: sources.SortRandom}))
	assert.False(t, pastSample(sources.AlbumQuery{Artist: "", Offset: 50, Limit: 5, Sort: sources.SortAdded}))

	page := afterSample()
	assert.Empty(t, page.Items)
	assert.Equal(t, sources.TotalUnknown, page.Total)
}

// TestCompareNames covers names comparing ignoring case first, and exactly when they differ
// only in case, so every pair of names has one order.
func TestCompareNames(t *testing.T) {
	t.Parallel()

	assert.Negative(t, compareNames("blue Lines", "Heligoland"))
	assert.Positive(t, compareNames("Mezzanine", "heligoland"))
	assert.Negative(t, compareNames("Dummy", "dummy"))
	assert.Zero(t, compareNames("Dummy", "Dummy"))
}

// uniq returns the distinct strings of items, in order.
//
// Parameters:
//   - items: the strings.
//
// Returns:
//   - []string: the first of each string.
func uniq(items []string) []string {
	seen := map[string]bool{}
	out := []string{}

	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}

	return out
}
