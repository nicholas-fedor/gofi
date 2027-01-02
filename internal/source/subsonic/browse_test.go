// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// slowCatalog answers every request in memory after 20 seconds, as a server with a large library can.
type slowCatalog struct {
	// served is what the server has.
	served subsonictest.Catalog
}

// RoundTrip returns the catalog's response, 20 seconds after the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: why the request's context ended before the response.
func (s *slowCatalog) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-time.After(20 * time.Second):
	}

	answer := httptest.NewRecorder()
	s.served.Serve(answer, req)

	return answer.Result(), nil
}

// TestServerAlbums covers pages of the newest albums with and without the total Navidrome sends.
//
// It also covers a page larger than one getAlbumList2 call returns and an artist's albums cut from
// one getArtist call. It covers the refusals too, with the calls each page costs the server.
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

// TestServerAlbumsSplitsLargePages covers a page larger than one getAlbumList2 call returns asking
// for the rest where the first call ended. Each album has the source key, its genre, and when the
// server added it.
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

// TestServerAlbumsSorted covers each order of the whole listing.
//
// It checks the getAlbumList2 list each order requests, with the byYear list spanning every year.
// The server's order comes back unchanged, with the total Navidrome sends. Navidrome's most played
// list leaves out the albums never played, and its total counts only the rest.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order, the list it requests, and the albums it returns.
	tests := []struct {
		// list are the type, fromYear, and toYear the server should see.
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

// TestServerArtistAlbumsSorted covers each order of one artist's albums.
//
// getArtist returns them by ID, and gofi sorts them itself, with no getAlbumList2 call. The orders
// are newest first, by name, by artist and then name, oldest first, and most played first. A random
// order returns one sample of the artist's albums, and its total counts only the sample.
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

// TestServerArtistAlbumsArticles covers an artist's kept albums by name, which are sorted again once the
// articles change and are otherwise read from the server once.
func TestServerArtistAlbumsArticles(t *testing.T) {
	t.Parallel()

	// Blue Lines sorts as Lines once Blue is an article.
	served := subsonictest.Catalog{List: subsonictest.CatalogDiscography(), Albums: 0, Total: true}
	fake := httptest.NewServer(http.HandlerFunc(served.Serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}
	fields := map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}

	var articles atomic.Pointer[catalog.Articles]

	articles.Store(new(catalog.DefaultArticles()))

	conn := Kind{Articles: func() catalog.Articles { return *articles.Load() }}.
		Connect(t.Context(), &acct, storedFor(t, &acct, fields), client)
	require.NoError(t, conn.Err)

	list := func() []string {
		page, err := conn.Browser.Albums(t.Context(), catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: catalog.SortName})
		require.NoError(t, err)

		return refs(page.Items)
	}

	assert.Equal(t, []string{"al2", "al3", "al1"}, list())
	assert.Equal(t, []string{"al2", "al3", "al1"}, list())
	assert.Equal(t, 1, count.calls("/rest/getArtist"), "the page is kept")

	articles.Store(new(catalog.ParseArticles("Blue")))
	assert.Equal(t, []string{"al3", "al2", "al1"}, list(), "other articles")
}

// TestServerAlbumsRandom covers a random listing.
//
// It makes one getAlbumList2 call from the top for the sample, which has at most 500 albums for a
// page of any size, and whose total counts the sample. A page past it costs no call at all, with or
// without an artist.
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

// TestServerAlbumsUnknownSort covers refusing a value that is not an album order before any call,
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

// TestServerShelves covers the server's genre and decade listings. The genres that have albums or
// songs come in name order, whatever case. The decades go from this one back to the 1950s. It also
// covers a failure to list the genres.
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
// server's order across its index groups, with the index's size as the total. It also covers the
// refusals, which send nothing.
func TestServerArtists(t *testing.T) {
	t.Parallel()

	// tests lists each artist page asked of a server holding five albums by three artists, two to
	// an index group.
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

// TestServerArtistIndexKept covers the artist index one getArtists call returns.
//
// The server keeps that index between pages and orders. A second page and another order ask for
// nothing more, since an order sorts a copy and never the kept index, until Forget makes the next
// page ask again.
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

// TestServerArtistsForgotten covers a refresh while a slow server still sends its artist index. The index is
// asked for again, and that call gets the whole API timeout too.
func TestServerArtistsForgotten(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		slow := &slowCatalog{served: subsonictest.Catalog{Albums: 5, Total: true, OpenSubsonic: true}}
		acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: "http://navidrome.test", ID: 3}

		server, err := newServer(
			&acct, map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}, &http.Client{Transport: slow},
		)
		require.NoError(t, err)

		asked := time.Now()

		time.AfterFunc(10*time.Second, server.Forget)

		page, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5})
		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)
		assert.Equal(t, 40*time.Second, time.Since(asked), "the index is asked for twice")
	})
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

// TestServerArtistOrders covers the artists in each order the server offers, either way. By name,
// they come in the server's order or that order turned around. By album count, ties come in the
// server's order. The order by when each was added is refused before any request.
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

// TestServerTrackOrders covers the one order in which search3 lists songs. Every other order is
// refused before any request, and so is that order run the other way. The server offers no track
// order to choose.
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

// TestServerListingFailures covers a server that goes away before the listing call failing the page
// with the call's failure, which is not retried.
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

// TestServerMarkerEmpty covers the answers that give no marker. A refused sign-in and a server that is down are
// failures.
func TestServerMarkerEmpty(t *testing.T) {
	t.Parallel()

	// tests lists the answers to getScanStatus.
	tests := []struct {
		// name names the case.
		name string
		// body is the answer's body.
		body string
		// status is its HTTP status.
		status int
		// wantErr reports whether the marker fails.
		wantErr bool
	}{
		{
			name: "lacks the method", status: http.StatusOK,
			body: `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"Unknown method"}}}`,
		},
		{name: "sends another page", status: http.StatusNotFound, body: "<html></html>"},
		{
			name: "tells administrators alone", status: http.StatusOK,
			body: `{"subsonic-response":{"status":"failed","error":{"code":50,"message":"Not authorized"}}}`,
		},
		{
			name: "counts nothing between scans", status: http.StatusOK,
			body: `{"subsonic-response":{"status":"ok","scanStatus":{"scanning":false,"count":0}}}`,
		},
		{
			name: "refuses the sign-in", status: http.StatusOK, wantErr: true,
			body: `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong password"}}}`,
		},
		{name: "is down", status: http.StatusBadGateway, body: "down", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := subsonictest.NewServer(t, func(resp http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "/rest/getScanStatus", req.URL.Path)
				resp.WriteHeader(tt.status)
				subsonictest.WriteJSON(resp, tt.body)
			})
			acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, ID: 3}

			server, err := newServer(
				&acct, map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}, httpx.NewClient(),
			)
			require.NoError(t, err)

			marker, err := server.Marker(t.Context())
			assert.Equal(t, tt.wantErr, err != nil, "%+v", err)
			assert.Empty(t, marker)
		})
	}
}

// TestServerMarker covers what the server says of its library. It gives when it last scanned and
// how many songs the scan counted, and says that it is busy while a scan runs.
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
