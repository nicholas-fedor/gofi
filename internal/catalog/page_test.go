// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCheckAlbumQuery covers the album pages every source refuses before it lists. Those are a page
// that starts before the first album or has none, a value that is no order, and a random order run
// the other way.
//
// Every order is accepted, from Recently added to Length, and any other order run the other way.
func TestCheckAlbumQuery(t *testing.T) {
	t.Parallel()

	// tests lists each album page and whether it is refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to check.
		query AlbumQuery
		// wantErr is whether the page is refused with ErrBadAlbumQuery.
		wantErr bool
	}{
		{name: "first page", query: AlbumQuery{Artist: "", Offset: 0, Limit: 1}},
		{name: "later page of an artist", query: AlbumQuery{Artist: "ar1", Offset: 200, Limit: 100}},
		{name: "negative offset", query: AlbumQuery{Artist: "", Offset: -1, Limit: 1}, wantErr: true},
		{name: "no limit", query: AlbumQuery{Artist: "", Offset: 0, Limit: 0}, wantErr: true},
		{name: "negative limit", query: AlbumQuery{Artist: "", Offset: 0, Limit: -5}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckAlbumQuery(tt.query)
			if tt.wantErr {
				require.ErrorIs(t, err, ErrBadAlbumQuery)

				return
			}

			require.NoError(t, err)
		})
	}

	for _, sort := range append(AlbumSorts(), SortGenre, SortTracks, SortLength) {
		require.NoError(t, CheckAlbumQuery(AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sort}), sort.String())
	}

	for _, sort := range []AlbumSort{SortAdded - 1, SortLength + 1} {
		err := CheckAlbumQuery(AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sort})
		require.ErrorIs(t, err, ErrUnsupportedSort)
		require.ErrorContains(t, err, sort.String())
	}

	require.NoError(t, CheckAlbumQuery(AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: SortYear, Reversed: true}))

	err := CheckAlbumQuery(AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: SortRandom, Reversed: true})
	require.ErrorIs(t, err, ErrUnsupportedSort, "a random order never runs the other way")
}

// TestPageItems covers cutting one page out of a whole listing, including pages that run past its
// end and a limit too large to add to the offset.
func TestPageItems(t *testing.T) {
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
		// limit is the most items the page has.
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

			assert.Equal(t, tt.want, PageItems(items, tt.offset, tt.limit))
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

	odd := func(n *int) (Track, bool) {
		return Track{Source: "", Ref: strconv.Itoa(*n), Title: "", Artist: "", Album: "", Year: 0, Duration: 0},
			*n%2 == 1
	}

	tracks := Playable([]int{1, 2, 3}, odd)
	require.Len(t, tracks, 2)
	assert.Equal(t, "1", tracks[0].Ref)
	assert.Equal(t, "3", tracks[1].Ref)
	assert.Empty(t, Playable([]int(nil), odd))

	page := PlayablePage(Page[int]{Items: []int{1, 2, 3}, Total: 9}, odd)
	assert.Equal(t, Page[Track]{Items: tracks, Total: 9, Skipped: 1}, page)
}

// TestDatedTracks covers the tracks a server lists with when it added each. All keep their order, their
// times, and their sort titles, and the one it cannot play is marked.
func TestDatedTracks(t *testing.T) {
	t.Parallel()

	// sent is one track as a server sent it.
	type sent struct {
		// id identifies the track, or is "" for one that cannot be played.
		id string
		// added is when the server added the track.
		added time.Time
		// sortName is the title the server sorts the track under.
		sortName string
	}

	day := time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	items := []sent{{id: "t1", added: day, sortName: "One"}, {id: "", added: day}, {id: "t2", added: time.Time{}}}

	dated := Dated(items,
		func(item *sent) (Track, bool) { return Track{Ref: item.id}, item.id != "" },
		func(item *sent) time.Time { return item.added },
		func(item *sent) string { return item.sortName })

	assert.Equal(t, []DatedTrack{
		{Added: day, SortTitle: "One", Track: Track{Ref: "t1"}},
		{Added: day, SortTitle: "", Track: Track{}, Unplayable: true},
		{Added: time.Time{}, SortTitle: "", Track: Track{Ref: "t2"}},
	}, dated)
}

// TestCollect covers a listing read whole.
//
// A short page ends it, and so does reaching the total a page names. A listing whose source counts
// nothing, or counts 0, ends only on a short page. A source that keeps sending full pages is read
// up to 100,000 entries, and a failed read fails the whole listing.
func TestCollect(t *testing.T) {
	t.Parallel()

	// tests lists each listing and how it is read.
	tests := []struct {
		// name names the case.
		name string
		// length is how many entries the listing holds.
		length int
		// total is the total each page names.
		total int
		// wantReads is how many pages are read.
		wantReads int
		// want is how many entries are returned.
		want int
	}{
		{name: "short last page", length: 25, total: 25, wantReads: 3, want: 25},
		{name: "total reached on a full page", length: 30, total: 30, wantReads: 3, want: 30},
		{name: "not counted", length: 30, total: TotalUnknown, wantReads: 4, want: 30},
		{name: "counted as 0", length: 30, total: 0, wantReads: 4, want: 30},
		{name: "empty", length: 0, total: 0, wantReads: 1, want: 0},
		{name: "endless", length: math.MaxInt, total: math.MaxInt, wantReads: 10_000, want: 100_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reads := 0

			got, err := Collect(t.Context(), 10, func(_ context.Context, offset int) (Page[int], error) {
				reads++

				items := make([]int, 0, 10)
				for i := offset; i < min(offset+10, tt.length); i++ {
					items = append(items, i)
				}

				return Page[int]{Items: items, Total: tt.total}, nil
			})
			require.NoError(t, err)
			assert.Equal(t, tt.wantReads, reads)
			require.Len(t, got, tt.want)

			for i, entry := range got {
				require.Equal(t, i, entry, "entries keep listing order")
			}
		})
	}

	t.Run("skipped entries", func(t *testing.T) {
		t.Parallel()

		var offsets []int

		got, err := Collect(t.Context(), 10, func(_ context.Context, offset int) (Page[int], error) {
			offsets = append(offsets, offset)

			return gappedPage(offset/10, 10, 25, 25, []int{3, 12, 13}), nil
		})
		require.NoError(t, err)
		assert.Equal(t, []int{0, 10, 20}, offsets, "the offsets count the skipped entries")
		assert.Len(t, got, 22)
	})

	t.Run("failed read", func(t *testing.T) {
		t.Parallel()

		refused := errors.New("refused")

		got, err := Collect(t.Context(), 10, func(_ context.Context, offset int) (Page[int], error) {
			if offset > 0 {
				return Page[int]{Items: nil, Total: 0}, refused
			}

			return Page[int]{Items: make([]int, 10), Total: TotalUnknown}, nil
		})
		require.ErrorIs(t, err, refused)
		assert.Nil(t, got)
	})
}
