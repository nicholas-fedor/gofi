// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerAlbums covers the walk across two music libraries:
//   - Pages that start in either, cross from one to the next or run past the end.
//   - Each library asked once per page, with its place in the page carried over from the counts
//     before it.
//   - The total summed.
//   - An artist's albums cut from one call.
//   - The refusals.
func TestServerAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked for and the listings it should cost in each library.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// first is the start and size of each listing of the first library.
		first [][2]string
		// second is the start and size of each listing of the second library.
		second [][2]string
		// query is the page asked for.
		query catalog.AlbumQuery
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "first page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2},
			want: []string{"320", "321"}, total: 5,
			first: [][2]string{{"0", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page across the libraries", query: catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 2},
			want: []string{"322", "420"}, total: 5,
			first: [][2]string{{"2", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page in the second library", query: catalog.AlbumQuery{Artist: "", Offset: 3, Limit: 5},
			want: []string{"420", "421"}, total: 5,
			first: [][2]string{{"3", "5"}}, second: [][2]string{{"0", "5"}},
		},
		{
			name: "every album", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10},
			want: []string{"320", "321", "322", "420", "421"}, total: 5,
			first: [][2]string{{"0", "10"}}, second: [][2]string{{"0", "7"}},
		},
		{
			name: "past the end", query: catalog.AlbumQuery{Artist: "", Offset: 50, Limit: 2},
			want: []string{}, total: 5,
			first: [][2]string{{"50", "2"}}, second: [][2]string{{"47", "2"}},
		},
		{
			name: "artist's albums", query: catalog.AlbumQuery{Artist: "310", Offset: 0, Limit: 10},
			want: []string{"320", "321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "page of an artist's albums", query: catalog.AlbumQuery{Artist: "310", Offset: 1, Limit: 1},
			want: []string{"321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "past an artist's albums", query: catalog.AlbumQuery{Artist: "311", Offset: 2, Limit: 5},
			want: []string{}, total: 1, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "artist that is not a rating key", query: catalog.AlbumQuery{Artist: "abc", Offset: 0, Limit: 5},
			wantErr: pms.ErrBadKey, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "unknown artist", query: catalog.AlbumQuery{Artist: "399", Offset: 0, Limit: 5},
			wantErr: pms.ErrNotFound, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "negative offset", query: catalog.AlbumQuery{Artist: "", Offset: -1, Limit: 5},
			wantErr: catalog.ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "empty page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 0},
			wantErr: catalog.ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.first, pageAt(t, count, plexFirst))
			assert.Equal(t, tt.second, pageAt(t, count, plexSecond))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			if tt.query.Artist == "" {
				assert.Equal(t, 1, count.calls(plexSections), "each page lists the libraries once")
			}
		})
	}
}

// TestServerAlbumsCarryKey covers an album becoming a listed album with the source key and its
// rating key as its ref. It carries the details the listing gives, including its first genre
// and when the server added it.
func TestServerAlbumsCarryKey(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{1, 0})

	page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Album]{
		Items: []catalog.Album{{
			Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", Genre: "Trip Hop",
			Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
		}},
		Total: 1,
	}, page)
}

// sortsAt reads the sort of each counted listing of path.
//
// Parameters:
//   - t: the test.
//   - count: the counted requests.
//   - path: the listing's path.
//
// Returns:
//   - []string: the sort of each listing, in order.
func sortsAt(t *testing.T, count *counter, path string) []string {
	t.Helper()

	sorts := make([]string, 0, count.calls(path))

	for _, sent := range count.sent(path) {
		query, err := url.ParseQuery(sent)
		require.NoError(t, err)

		sorts = append(sorts, query.Get("sort"))
	}

	return sorts
}

// TestServerAlbumsSorted covers every order of the walk across two music libraries. It checks
// the sort each library is asked for. It checks each library's albums in that order, the first
// library's before the second's. Album 3-10 sorts by name before Album 3-2. Every album shares
// a year, so the year order falls back on names. The fake's play counts are each album's number
// modulo 3.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	byName := []string{"320", "321", "3210", "3211", "322", "323", "324", "325", "326", "327", "328", "329", "420", "421"}
	made := []string{"320", "321", "322", "323", "324", "325", "326", "327", "328", "329", "3210", "3211", "420", "421"}

	// tests lists each order, the sort it sends and the albums it returns.
	tests := []struct {
		// param is the sort parameter each library should be asked for.
		param string
		// want are the Refs of the albums listed.
		want []string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, param: "addedAt:desc", want: made},
		{sort: catalog.SortName, param: "titleSort", want: byName},
		{
			sort: catalog.SortArtist, param: "artist.titleSort,album.titleSort,album.index,album.id,album.originallyAvailableAt",
			want: made,
		},
		{sort: catalog.SortYear, param: "year,titleSort", want: byName},
		{
			sort: catalog.SortPlays, param: "viewCount:desc",
			want: []string{"322", "325", "328", "3211", "321", "324", "327", "3210", "320", "323", "326", "329", "421", "420"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{12, 2})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 20, Sort: tt.sort})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 14, page.Total)
			assert.Equal(t, []string{tt.param}, sortsAt(t, count, plexFirst))
			assert.Equal(t, []string{tt.param}, sortsAt(t, count, plexSecond))
		})
	}
}

// TestServerArtistAlbumsSorted covers every order of one artist's albums. One children call
// returns them in the server's order, and gofi sorts them itself with no library listing. The
// most played order puts Album 3-11, played twice, before Album 3-10, played once. A random order holds one
// sample of the artist's albums, counting only itself.
func TestServerArtistAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order and the albums it returns.
	tests := []struct {
		// want are the Refs of the albums on the page.
		want []string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, want: []string{"3210", "3211"}},
		{sort: catalog.SortName, want: []string{"3210", "3211"}},
		{sort: catalog.SortArtist, want: []string{"3210", "3211"}},
		{sort: catalog.SortYear, want: []string{"3210", "3211"}},
		{sort: catalog.SortPlays, want: []string{"3211", "3210"}},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{12, 2})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "315", Offset: 0, Limit: 5, Sort: tt.sort})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 2, page.Total)
			assert.Equal(t, 1, count.calls("/library/metadata/315/children"))
			assert.Zero(t, count.calls(plexFirst))
		})
	}

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		server, _, _ := countedServer(t, [2]int{12, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "315", Offset: 0, Limit: 1, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Contains(t, []string{"3210", "3211"}, page.Items[0].Ref)
		assert.Equal(t, 1, page.Total)
	})
}

// TestServerAlbumsRandom covers a random listing drawing its one sample from every music
// library:
//   - Each library asked once from the top for up to the whole page.
//   - The albums shuffled together and cut to the page.
//   - A total that counts the sample.
//   - No request at all for a page past it or an order that names none.
func TestServerAlbumsRandom(t *testing.T) {
	t.Parallel()

	every := []string{"320", "321", "322", "420", "421"}

	t.Run("sample", func(t *testing.T) {
		t.Parallel()

		server, count, _ := countedServer(t, [2]int{3, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 4, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 4)
		assert.Equal(t, 4, page.Total)
		assert.Subset(t, every, refs(page.Items))
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), 4, "no album twice")
		assert.Equal(t, [][2]string{{"0", "4"}}, pageAt(t, count, plexFirst))
		assert.Equal(t, [][2]string{{"0", "4"}}, pageAt(t, count, plexSecond))
		assert.Equal(t, []string{"random"}, sortsAt(t, count, plexSecond))
	})

	t.Run("every album", func(t *testing.T) {
		t.Parallel()

		server, _, _ := countedServer(t, [2]int{3, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortRandom})
		require.NoError(t, err)
		assert.ElementsMatch(t, every, refs(page.Items))
		assert.Equal(t, 5, page.Total)
	})

	// tests lists the pages that cost no request.
	tests := []struct {
		// name names the case.
		name string
		// query is the page asked for.
		query catalog.AlbumQuery
	}{
		{name: "past the sample", query: catalog.AlbumQuery{Artist: "", Offset: 4, Limit: 4, Sort: catalog.SortRandom}},
		{name: "past an artist's sample", query: catalog.AlbumQuery{Artist: "310", Offset: 1, Limit: 4, Sort: catalog.SortRandom}},
		{name: "unknown order", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 4, Sort: catalog.AlbumSort(99)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			assert.Zero(t, count.total())

			if tt.query.Sort != catalog.SortRandom {
				require.ErrorIs(t, err, catalog.ErrUnsupportedSort)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, page.Items)
			assert.Equal(t, catalog.TotalUnknown, page.Total)
		})
	}
}
