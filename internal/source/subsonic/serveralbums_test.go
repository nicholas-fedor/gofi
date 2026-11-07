// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestServerAlbums covers pages of the newest albums with and without the total Navidrome
// sends. It also covers a page larger than one getAlbumList2 call returns and an artist's
// albums cut from one getArtist call. It covers the refusals too, with the calls each page
// costs the server.
func TestServerAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked of a server and the calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// catalog is what the server holds.
		catalog subsonictest.Catalog
		// query is the page asked for.
		query catalog.AlbumQuery
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// total is the listing's total the page should report.
		total int
		// lists is how many getAlbumList2 calls the page should cost.
		lists int
		// artists is how many getArtist calls the page should cost.
		artists int
	}{
		{
			name: "first page", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2}, want: []string{"al0", "al1"}, total: 5, lists: 1,
		},
		{
			name: "short last page", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: 4, Limit: 2}, want: []string{"al4"}, total: 5, lists: 1,
		},
		{
			name: "past the end", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: 9, Limit: 2}, want: []string{}, total: 5, lists: 1,
		},
		{
			name: "no total from the server", catalog: subsonictest.Catalog{Albums: 5, Total: false},
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2}, want: []string{"al0", "al1"},
			total: catalog.TotalUnknown, lists: 1,
		},
		{
			name: "page larger than one call", catalog: subsonictest.Catalog{Albums: 700, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: 100, Limit: 600}, want: numbered("al", 100, 700), total: 700,
			lists: 2,
		},
		{
			name: "large page that ends early", catalog: subsonictest.Catalog{Albums: 520, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 600}, want: numbered("al", 0, 520), total: 520,
			lists: 2,
		},
		{
			name: "artist's albums", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10}, want: []string{"al2", "al3"}, total: 2,
			artists: 1,
		},
		{
			name: "page of an artist's albums", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 1, Limit: 1}, want: []string{"al3"}, total: 2, artists: 1,
		},
		{
			name: "past an artist's albums", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "ar2", Offset: 1, Limit: 1}, want: []string{}, total: 1, artists: 1,
		},
		{
			name: "unknown artist", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "ar9", Offset: 0, Limit: 1}, wantErr: ErrNotFound, artists: 1,
		},
		{
			name: "negative offset", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "", Offset: -1, Limit: 2}, wantErr: catalog.ErrBadAlbumQuery,
		},
		{
			name: "empty page", catalog: subsonictest.Catalog{Albums: 5, Total: true},
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 0}, wantErr: catalog.ErrBadAlbumQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, tt.catalog)

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.lists, count.calls("/rest/getAlbumList2"))
			assert.Equal(t, tt.artists, count.calls("/rest/getArtist"))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)
		})
	}
}

// TestServerAlbumsSplitsLargePages covers a page larger than one getAlbumList2 call returns
// asking for the rest where the first call ended. Each album carries the source key, its genre
// and when the server added it.
func TestServerAlbumsSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 700, Total: true})

	page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 100, Limit: 600})
	require.NoError(t, err)
	require.Len(t, page.Items, 600)

	sent := count.sent("/rest/getAlbumList2")
	require.Len(t, sent, 2)

	first, err := url.ParseQuery(sent[0])
	require.NoError(t, err)
	assert.Equal(t, []string{"100", "500"}, []string{first.Get("offset"), first.Get("size")})

	second, err := url.ParseQuery(sent[1])
	require.NoError(t, err)
	assert.Equal(t, []string{"600", "100"}, []string{second.Get("offset"), second.Get("size")})

	assert.Equal(t, catalog.Album{
		Source: serverKey, Ref: "al100", Title: "Album 100", Artist: "Artist 50", Genre: "Trip Hop",
		Added: fakeAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
	}, page.Items[0])
}

// TestServerAlbumsSorted covers every order of the whole listing. It checks the getAlbumList2
// list each order asks for, with the byYear list spanning every year. The server's order comes
// back unchanged, with the total Navidrome sends. Navidrome's most played list leaves out the
// albums never played, so its total counts only the rest.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order, the list it asks for and the albums it returns.
	tests := []struct {
		// list are the type, fromYear and toYear the server should see.
		list []string
		// want are the Refs of the albums on the page.
		want []string
		// total is the listing's total the page should report.
		total int
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{
			sort: catalog.SortAdded, list: []string{"newest", "", ""},
			want: []string{"al6", "al3", "al4", "al1", "al5", "al2"}, total: 6,
		},
		{
			sort: catalog.SortName, list: []string{"alphabeticalByName", "", ""},
			want: []string{"al2", "al6", "al4", "al3", "al5", "al1"}, total: 6,
		},
		{
			sort: catalog.SortArtist, list: []string{"alphabeticalByArtist", "", ""},
			want: []string{"al6", "al5", "al2", "al3", "al1", "al4"}, total: 6,
		},
		{
			sort: catalog.SortYear, list: []string{"byYear", "0", "9999"},
			want: []string{"al6", "al2", "al4", "al5", "al1", "al3"}, total: 6,
		},
		{
			sort: catalog.SortPlays, list: []string{"frequent", "", ""},
			want: []string{"al4", "al1", "al3", "al6"}, total: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: tt.sort})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			sent := count.sent("/rest/getAlbumList2")
			require.Len(t, sent, 1)

			query, err := url.ParseQuery(sent[0])
			require.NoError(t, err)
			list := []string{query.Get("type"), query.Get("fromYear"), query.Get("toYear")}
			assert.Equal(t, tt.list, list)
			assert.Equal(t, []string{"0", "10"}, []string{query.Get("offset"), query.Get("size")})
		})
	}
}

// TestServerArtistAlbumsSorted covers every order of one artist's albums, which getArtist
// returns by ID. gofi sorts them itself, with no getAlbumList2 call. The orders are newest
// first, by name, by artist and then name, oldest first and most played first. A random order
// holds one sample of the artist's albums, counting only itself.
func TestServerArtistAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order and page and the albums it returns.
	tests := []struct {
		// want are the Refs of the albums on the page.
		want []string
		// query is the page asked for.
		query catalog.AlbumQuery
	}{
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortAdded},
			want:  []string{"al3", "al1", "al2"},
		},
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortName},
			want:  []string{"al2", "al3", "al1"},
		},
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortArtist},
			want:  []string{"al2", "al3", "al1"},
		},
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortYear},
			want:  []string{"al2", "al1", "al3"},
		},
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 1, Limit: 1, Sort: catalog.SortYear},
			want:  []string{"al1"},
		},
		{
			query: catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortPlays},
			want:  []string{"al1", "al3", "al2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.query.Sort.String()+"/"+strconv.Itoa(tt.query.Offset), func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

			page, err := server.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 3, page.Total)
			assert.Equal(t, 1, count.calls("/rest/getArtist"))
			assert.Zero(t, count.calls("/rest/getAlbumList2"))
		})
	}

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 2, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 2)
		assert.Subset(t, []string{"al1", "al2", "al3"}, refs(page.Items))
		assert.NotEqual(t, page.Items[0].Ref, page.Items[1].Ref)
		assert.Equal(t, 2, page.Total)
		assert.Equal(t, 1, count.calls("/rest/getArtist"))
	})
}

// TestServerAlbumsRandom covers a random listing. It makes one getAlbumList2 call from the top
// for the sample, which holds at most 500 albums however large the page. The total counts the
// sample. A page past it costs no call at all, with or without an artist.
func TestServerAlbumsRandom(t *testing.T) {
	t.Parallel()

	t.Run("sample", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 4, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 4)
		assert.Equal(t, 4, page.Total, "the sample counts itself, not the server's 6")
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), len(page.Items), "no album twice")

		sent := count.sent("/rest/getAlbumList2")
		require.Len(t, sent, 1)

		query, err := url.ParseQuery(sent[0])
		require.NoError(t, err)
		assert.Equal(t, []string{"random", "0", "4"}, []string{query.Get("type"), query.Get("offset"), query.Get("size")})
	})

	t.Run("large sample", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{List: nil, Albums: 700, Total: true})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 600, Sort: catalog.SortRandom})
		require.NoError(t, err)
		assert.Len(t, page.Items, 500)
		assert.Equal(t, 500, page.Total)
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), 500, "no album twice")
		assert.Equal(t, 1, count.calls("/rest/getAlbumList2"), "a second call would reshuffle")
	})

	for _, artist := range []string{"", "ar1"} {
		t.Run("past the sample/"+artist, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{
				Artist: artist, Offset: 4, Limit: 4, Sort: catalog.SortRandom,
			})
			require.NoError(t, err)
			assert.Empty(t, page.Items)
			assert.Equal(t, catalog.TotalUnknown, page.Total)
			assert.Zero(t, count.total())
		})
	}
}

// TestServerAlbumsUnknownSort covers refusing a value that names no order before any call,
// with or without an artist.
func TestServerAlbumsUnknownSort(t *testing.T) {
	t.Parallel()

	for _, artist := range []string{"", "ar1"} {
		server, count := connected(t, subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true})

		_, err := server.Albums(t.Context(), catalog.AlbumQuery{
			Artist: artist, Offset: 0, Limit: 4, Sort: catalog.AlbumSort(99),
		})
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
		assert.Zero(t, count.total())
	}
}
