// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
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
		// catalog is what the server has.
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
			query: catalog.AlbumQuery{Artist: "ar9", Offset: 0, Limit: 1}, wantErr: api.ErrNotFound, artists: 1,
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
// asking for the rest where the first call ended. Each album has the source key, its genre and
// when the server added it.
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
		Source: serverKey, Ref: "al100", Title: "Album 100", Artist: "Artist 50", ArtistRef: "ar50", Genre: "Trip Hop",
		Added: fakeAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
	}, page.Items[0])
}

// TestServerAlbumsSorted covers each order of the whole listing. It checks the getAlbumList2
// list each order requests, with the byYear list spanning every year. The server's order comes
// back unchanged, with the total Navidrome sends. Navidrome's most played list leaves out the
// albums never played. Its total counts only the rest.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order, the list it requests and the albums it returns.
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

// TestServerArtistAlbumsSorted covers each order of one artist's albums, which getArtist
// returns by ID. gofi sorts them itself, with no getAlbumList2 call. The orders are newest
// first, by name, by artist and then name, oldest first and most played first. A random order
// returns one sample of the artist's albums, and its total counts only the sample.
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
// for the sample, which has at most 500 albums for a page of any size. The total counts the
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

// TestServerAlbumsUnknownSort covers refusing a value that is not an album order before any
// call, with or without an artist.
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

// TestServerShelves covers the server's genre and decade listings: the genres that have albums or
// songs in name order, whatever case, a failure to list them, and the decades from this one back
// to the 1950s.
func TestServerShelves(t *testing.T) {
	t.Parallel()

	var fail atomic.Bool

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"value":"trip hop","albumCount":3},{"value":"Ambient","songCount":2},{"value":"Empty"},{"value":""}]}}}`)
	}))
	t.Cleanup(fake.Close)

	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}
	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New("key")}, httpx.NewClient())
	require.NoError(t, err)

	shelves := server.Shelves()
	require.NotNil(t, shelves.Genres)
	require.NotNil(t, shelves.Decades)

	genres, err := shelves.Genres(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"Ambient", "trip hop"}, genres)

	fail.Store(true)

	_, err = shelves.Genres(t.Context())
	require.Error(t, err)

	decades, err := shelves.Decades(t.Context())
	require.NoError(t, err)
	assert.Equal(t, time.Now().Year()/10*10, decades[0], "this decade first")
	assert.Equal(t, oldestDecade, decades[len(decades)-1])
}

// TestServerArtists covers pages cut from the whole index one getArtists call returns, in the
// server's order across its index groups. The index's size is the total. It also covers the
// refusals, which send nothing.
func TestServerArtists(t *testing.T) {
	t.Parallel()

	// tests lists each artist page asked of a server holding five albums by three artists, two
	// to an index group.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the artists on the page.
		want []string
		// query is the page asked for.
		query catalog.ListQuery
		// calls is how many getArtists calls the page should cost.
		calls int
	}{
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 2}, want: []string{"ar0", "ar1"}, calls: 1},
		{
			name: "page across index groups", query: catalog.ListQuery{Offset: 1, Limit: 2},
			want: []string{"ar1", "ar2"}, calls: 1,
		},
		{name: "short last page", query: catalog.ListQuery{Offset: 2, Limit: 2}, want: []string{"ar2"}, calls: 1},
		{name: "past the end", query: catalog.ListQuery{Offset: 5, Limit: 2}, want: []string{}, calls: 1},
		{name: "negative offset", query: catalog.ListQuery{Offset: -1, Limit: 2}, wantErr: catalog.ErrBadListQuery},
		{name: "empty page", query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 5, Total: true, OpenSubsonic: true})

			page, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			assert.Equal(t, tt.calls, count.calls("/rest/getArtists"))
			assert.Equal(t, tt.calls, count.total(), "an artist page sends getArtists alone")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, artistRefs(page.Items))
			assert.Equal(t, 3, page.Total)
		})
	}
}

// TestServerArtistIndexKept covers the artist index one getArtists call returns, which the server
// keeps between pages and orders. A second page and another order ask for nothing more, and an
// order sorts a copy, never the kept index. Forget makes the next page ask again.
func TestServerArtistIndexKept(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})

	first, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)

	_, err = server.Artists(t.Context(), catalog.ArtistQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)

	_, err = server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5, Sort: catalog.ArtistAlbums, Reversed: true})
	require.NoError(t, err)

	again, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, first.Items, again.Items, "an order leaves the kept index in the server's order")
	assert.Equal(t, 1, count.calls("/rest/getArtists"), "one index for every page and order")

	server.Forget()

	_, err = server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 2, count.calls("/rest/getArtists"), "a forgotten index is asked for again")
}

// TestServerArtistsCarryKey covers an artist becoming a listed artist with the source key,
// its ID as its ref, and the album count the index gives.
func TestServerArtistsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, subsonictest.Catalog{Albums: 5, Total: true, OpenSubsonic: false})

	page, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Artist{
		{Source: serverKey, Ref: "ar1", Name: "Artist 1", Albums: 2},
		{Source: serverKey, Ref: "ar2", Name: "Artist 2", Albums: 1},
	}, page.Items)
}

// TestServerTracks covers pages of every song from an OpenSubsonic server and a page larger
// than one search3 call returns. It also covers the unknown total and the refusals, which send
// nothing.
func TestServerTracks(t *testing.T) {
	t.Parallel()

	// tests lists each track page asked of a server and the search3 calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// first and last are the Refs of the first and last tracks on the page, or "" for none.
		first, last string
		// albums is how many albums the server holds, two songs to each.
		albums int
		// query is the page asked for.
		query catalog.ListQuery
		// size is how many tracks the page should hold.
		size int
		// calls is how many search3 calls the page should cost.
		calls int
	}{
		{
			name: "first page", albums: 3, query: catalog.ListQuery{Offset: 0, Limit: 3},
			first: "s0-1", last: "s1-1", size: 3, calls: 1,
		},
		{
			name: "short last page", albums: 3, query: catalog.ListQuery{Offset: 4, Limit: 5},
			first: "s2-1", last: "s2-2", size: 2, calls: 1,
		},
		{name: "past the end", albums: 3, query: catalog.ListQuery{Offset: 9, Limit: 2}, calls: 1},
		{
			name: "page larger than one call", albums: 400, query: catalog.ListQuery{Offset: 100, Limit: 600},
			first: "s50-1", last: "s349-2", size: 600, calls: 2,
		},
		{
			name: "large page that ends early", albums: 260, query: catalog.ListQuery{Offset: 0, Limit: 600},
			first: "s0-1", last: "s259-2", size: 520, calls: 2,
		},
		{
			name: "negative offset", albums: 3, query: catalog.ListQuery{Offset: -1, Limit: 2},
			wantErr: catalog.ErrBadListQuery,
		},
		{name: "empty page", albums: 3, query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: tt.albums, Total: true, OpenSubsonic: true})

			page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			assert.Equal(t, tt.calls, count.calls("/rest/search3"))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.total(), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			require.Len(t, page.Items, tt.size)
			assert.Equal(t, catalog.TotalUnknown, page.Total)

			if tt.size > 0 {
				assert.Equal(t, tt.first, page.Items[0].Ref)
				assert.Equal(t, tt.last, page.Items[tt.size-1].Ref)
			}
		})
	}
}

// TestServerTracksSplitsLargePages covers a page larger than one search3 call returns asking
// for the rest where the first call ended. Every call requests songs alone. Each track has the
// source key, its song ID as its ref, and its numbers, genre and format.
func TestServerTracksSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 400, Total: true, OpenSubsonic: true})

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 100, Limit: 600})
	require.NoError(t, err)
	require.Len(t, page.Items, 600)

	sent := count.sent("/rest/search3")
	require.Len(t, sent, 2)

	for i, want := range [][2]string{{"100", "500"}, {"600", "100"}} {
		params, parseErr := url.ParseQuery(sent[i])
		require.NoError(t, parseErr)
		assert.Equal(t, want, [2]string{params.Get("songOffset"), params.Get("songCount")})
		assert.Equal(t, [3]string{`""`, "0", "0"},
			[3]string{params.Get("query"), params.Get("artistCount"), params.Get("albumCount")})
	}

	assert.Equal(t, catalog.Track{
		Source: serverKey, Ref: "s50-1", Title: "Song 50-1", Artist: "Artist 25", Album: "Album 50",
		AlbumRef: "al50", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 1, Duration: time.Minute,
	}, page.Items[0])
}

// TestServerArtistOrders covers the artists in each order the server offers, either way: by name
// in the server's order and that order turned around, and by album count with ties in the server's
// order. The order by when each was added is refused before any request.
func TestServerArtistOrders(t *testing.T) {
	t.Parallel()

	artists := []api.Artist{
		{ID: "a", Name: "Air", AlbumCount: 2},
		{ID: "b", Name: "The Beatles", AlbumCount: 5},
		{ID: "c", Name: "Can", AlbumCount: 2},
		{ID: "d", Name: "Dido", AlbumCount: 1},
	}

	ids := func(query catalog.ArtistQuery) []string {
		listed := slices.Clone(artists)
		sortArtists(listed, &query)

		out := make([]string, 0, len(listed))
		for _, artist := range listed {
			out = append(out, artist.ID)
		}

		return out
	}

	assert.Equal(t, []string{"a", "b", "c", "d"}, ids(catalog.ArtistQuery{Sort: catalog.ArtistName}))
	assert.Equal(t, []string{"d", "c", "b", "a"}, ids(catalog.ArtistQuery{Sort: catalog.ArtistName, Reversed: true}))
	assert.Equal(t, []string{"b", "a", "c", "d"}, ids(catalog.ArtistQuery{Sort: catalog.ArtistAlbums}))
	assert.Equal(t, []string{"d", "a", "c", "b"}, ids(catalog.ArtistQuery{Sort: catalog.ArtistAlbums, Reversed: true}))

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})

	_, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5, Sort: catalog.ArtistAdded})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Zero(t, count.calls("/rest/getArtists"), "a refused order asks for nothing")
}

// TestServerTrackOrders covers the one order in which search3 lists songs. Every other order
// is refused before any request, and so is that order run the other way. The server offers no
// track order to choose.
func TestServerTrackOrders(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})

	for _, query := range []catalog.TrackQuery{
		{Offset: 0, Limit: 2, Sort: catalog.TrackTitle, Reversed: false},
		{Offset: 0, Limit: 2, Sort: catalog.TrackArtist, Reversed: true},
	} {
		_, err := server.Tracks(t.Context(), query)
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort, query.Sort.String())
	}

	assert.Zero(t, count.calls("/rest/search3"), "a refused order asks for nothing")
	assert.Equal(t, source.Orders{
		Reversible: []catalog.AlbumSort{catalog.SortYear}, Artists: []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAlbums},
		Tracks: nil,
	}, server.Orders())
}

// TestServerTracksNeedOpenSubsonic covers the ping whose result determines whether a server can
// list every track. A server without the OpenSubsonic extensions fails with
// source.ErrNoTrackListing without being asked for songs. That error matches
// errors.ErrUnsupported and not source.ErrSignIn. Later calls and calls after Describe reuse
// what a ping found. A failed ping is tried again.
func TestServerTracksNeedOpenSubsonic(t *testing.T) {
	t.Parallel()

	page := catalog.TrackQuery{Offset: 0, Limit: 2}

	t.Run("plain Subsonic server", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: false})

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, source.ErrNoTrackListing)
			require.ErrorIs(t, err, errors.ErrUnsupported)
			require.NotErrorIs(t, err, source.ErrSignIn)
		}

		assert.Equal(t, 1, count.calls("/rest/ping"), "the first ping's answer is kept")
		assert.Zero(t, count.calls("/rest/search3"), "a plain server is asked for no songs")
	})

	t.Run("after Describe", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})

		software, err := server.Describe(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "navidrome", software)

		tracks, err := server.Tracks(t.Context(), page)
		require.NoError(t, err)
		assert.Equal(t, []string{"s0-1", "s0-2"}, trackRefs(tracks.Items))
		assert.Equal(t, 1, count.calls("/rest/ping"), "Describe's ping is reused")
	})

	t.Run("failed ping", func(t *testing.T) {
		t.Parallel()

		server, count := connectedWithKey(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true}, "wrong")

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, signin.ErrRefused)
			require.EqualError(t, err, "ping: server error 40: Wrong username or password")
			assert.Nil(t, server.openSubsonic.Load(), "a failed ping records nothing")
		}

		assert.Equal(t, 2, count.calls("/rest/ping"), "a failed ping is tried again")
		assert.Zero(t, count.calls("/rest/search3"))
	})
}

// TestServerListingFailures covers a server that goes away before the listing call failing
// the page with the call's failure, which is not retried.
func TestServerListingFailures(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})
	count.refuse("/rest/search3")
	count.refuse("/rest/getArtists")

	_, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/search3"))

	_, err = server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/getArtists"))
}

// TestServerMarker covers what the server says of its library: when it last scanned and how many
// songs the scan counted, and that it is busy while a scan runs.
func TestServerMarker(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3})

	marker, err := server.Marker(t.Context())
	require.NoError(t, err)
	assert.Equal(t, subsonictest.CatalogScanned+"/6", marker)
	assert.Equal(t, 1, count.calls("/rest/getScanStatus"))

	scanning, _ := connected(t, subsonictest.Catalog{Albums: 3, Scanning: true})

	_, err = scanning.Marker(t.Context())
	require.ErrorIs(t, err, source.ErrLibraryBusy)
}
