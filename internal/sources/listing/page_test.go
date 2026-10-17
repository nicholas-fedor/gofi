// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listing

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestCheckAlbumQuery covers the album pages every server refuses before sending a request: a
// page that starts before the first album or holds none, and an order outside [AlbumSorts].
// Every order of [AlbumSorts] is accepted.
func TestCheckAlbumQuery(t *testing.T) {
	t.Parallel()

	// tests lists each album page and whether it is refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to check.
		query sources.AlbumQuery
		// wantErr is whether the page is refused with sources.ErrBadAlbumQuery.
		wantErr bool
	}{
		{name: "first page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1}},
		{name: "later page of an artist", query: sources.AlbumQuery{Artist: "ar1", Offset: 200, Limit: 100}},
		{name: "negative offset", query: sources.AlbumQuery{Artist: "", Offset: -1, Limit: 1}, wantErr: true},
		{name: "no limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0}, wantErr: true},
		{name: "negative limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: -5}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckAlbumQuery(tt.query)
			if tt.wantErr {
				require.ErrorIs(t, err, sources.ErrBadAlbumQuery)

				return
			}

			require.NoError(t, err)
		})
	}

	for _, sort := range AlbumSorts() {
		require.NoError(t, CheckAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sort}), sort.String())
	}

	err := CheckAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sources.AlbumSort(99)})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
	assert.ErrorContains(t, err, "AlbumSort(99)")
}

// TestWindow covers cutting one page out of a whole listing, including pages that run past its
// end and a limit too large to add to the offset.
func TestWindow(t *testing.T) {
	t.Parallel()

	items := []int{1, 2, 3, 4, 5}

	// tests lists each page cut out of the five items.
	tests := []struct {
		// name names the case.
		name string
		// want are the items on the page.
		want []int
		// offset is how many items come before the page.
		offset int
		// limit is the most items the page holds.
		limit int
	}{
		{name: "first page", offset: 0, limit: 2, want: []int{1, 2}},
		{name: "middle page", offset: 2, limit: 2, want: []int{3, 4}},
		{name: "short last page", offset: 3, limit: 5, want: []int{4, 5}},
		{name: "at the end", offset: 5, limit: 1, want: []int{}},
		{name: "past the end", offset: 9, limit: 1, want: []int{}},
		{name: "no bound", offset: 1, limit: math.MaxInt, want: []int{2, 3, 4, 5}},
		{name: "full page", offset: 0, limit: 0, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Window(items, tt.offset, tt.limit))
		})
	}
}

// TestConverters covers each keeping every item in order and playable leaving out the tracks
// its converter rejects.
func TestConverters(t *testing.T) {
	t.Parallel()

	double := func(n *int) int { return *n * 2 }
	assert.Equal(t, []int{2, 4, 6}, Convert([]int{1, 2, 3}, double))
	assert.Empty(t, Convert([]int(nil), double))

	odd := func(n *int) (sources.Track, bool) {
		return sources.Track{Source: "", Ref: strconv.Itoa(*n), Title: "", Artist: "", Album: "", Year: 0, Duration: 0},
			*n%2 == 1
	}

	tracks := Playable([]int{1, 2, 3}, odd)
	require.Len(t, tracks, 2)
	assert.Equal(t, "1", tracks[0].Ref)
	assert.Equal(t, "3", tracks[1].Ref)
	assert.Empty(t, Playable([]int(nil), odd))
}
