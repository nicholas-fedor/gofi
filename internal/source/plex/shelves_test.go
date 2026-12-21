// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The paths that list the genres of the fake's two music libraries.
const (
	// plexFirstGenres lists the genres of the first music library's albums.
	plexFirstGenres = "/library/sections/3/genre"
	// plexSecondGenres lists the genres of the second music library's albums.
	plexSecondGenres = "/library/sections/4/genre"
)

// TestServerShelves covers the genres and decades of the albums of both music libraries. A genre
// both libraries have is listed once, and the genres are by name and the decades newest first. A
// library without albums offers none.
func TestServerShelves(t *testing.T) {
	t.Parallel()

	// tests lists each pair of library sizes and the listings they should give.
	tests := []struct {
		// name names the case.
		name string
		// genres are the genres listed.
		genres []string
		// decades are the decades listed.
		decades []int
		// sizes are the album counts of the two libraries.
		sizes [2]int
	}{
		{name: "both libraries", sizes: [2]int{3, 2}, genres: []string{"Downtempo", "Trip Hop"}, decades: []int{2000, 1990}},
		{name: "first library", sizes: [2]int{3, 0}, genres: []string{"Trip Hop"}, decades: []int{1990}},
		{name: "no albums", sizes: [2]int{0, 0}, genres: nil, decades: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, tt.sizes)
			shelves := server.Shelves()

			genres, err := shelves.Genres(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.genres, genres)
			assert.Equal(t, []int{1, 1}, []int{count.calls(plexFirstGenres), count.calls(plexSecondGenres)})

			decades, err := shelves.Decades(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.decades, decades)
		})
	}
}

// TestServerShelvesFailure covers a library whose genres or decades cannot be listed failing the
// whole listing, since a listing without one library's choices would hide them.
func TestServerShelvesFailure(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{3, 2})
	count.refuse(plexSecondGenres)
	count.refuse("/library/sections/4/decade")

	genres, err := server.Shelves().Genres(t.Context())
	require.ErrorContains(t, err, "list genres")
	assert.Nil(t, genres)

	decades, err := server.Shelves().Decades(t.Context())
	require.ErrorContains(t, err, "list decades")
	assert.Nil(t, decades)
}

// TestServerShelfAlbums covers listing one genre's or one decade's albums across both music
// libraries.
//
// Each library's albums of a genre are asked for by the tag ID that library keys it with, looked up
// by the genre's name. A library without the genre is not asked for albums, and a decade is asked
// of every library by its first year.
func TestServerShelfAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each listing and what it should list and send.
	tests := []struct {
		// name names the case.
		name string
		// want are the Refs of the albums listed.
		want []string
		// first is the genre or decade parameter of each listing of the first library.
		first []string
		// second is the genre or decade parameter of each listing of the second library.
		second []string
		// query is the listing.
		query catalog.AlbumQuery
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "genre of both libraries", query: catalog.AlbumQuery{Genre: "Trip Hop", Limit: 10},
			want: []string{"320", "321", "322", "420", "421"}, total: 5,
			first: []string{"genre=301"}, second: []string{"genre=401"},
		},
		{
			name: "genre of the second library", query: catalog.AlbumQuery{Genre: "Downtempo", Limit: 10},
			want: []string{"420", "421"}, total: 2, first: []string{}, second: []string{"genre=402"},
		},
		{
			name: "genre of neither", query: catalog.AlbumQuery{Genre: "Jazz", Limit: 10},
			want: []string{}, total: 0, first: []string{}, second: []string{},
		},
		{
			name: "decade of the first library", query: catalog.AlbumQuery{Decade: 1990, Limit: 10, Sort: catalog.SortName},
			want: []string{"320", "321", "322"}, total: 3,
			first: []string{"decade=1990"}, second: []string{"decade=1990"},
		},
		{
			name: "decade of the second library", query: catalog.AlbumQuery{Decade: 2000, Offset: 1, Limit: 10},
			want: []string{"421"}, total: 2, first: []string{"decade=2000"}, second: []string{"decade=2000"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)
			assert.Equal(t, tt.first, shelfOf(t, count.sent(plexFirst)))
			assert.Equal(t, tt.second, shelfOf(t, count.sent(plexSecond)))
		})
	}
}

// TestServerShelfSample covers a random listing of a genre drawing its sample from the genre's
// albums alone.
func TestServerShelfSample(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{3, 2})

	page, err := server.Albums(t.Context(), catalog.AlbumQuery{Genre: "Downtempo", Limit: 10, Sort: catalog.SortRandom})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"420", "421"}, refs(page.Items))
	assert.Equal(t, 2, page.Total)
}

// shelfOf reads the genre or decade parameter of each counted album listing.
//
// Parameters:
//   - t: the test.
//   - sent: the query strings of the listings, in order.
//
// Returns:
//   - []string: each listing's genre or decade as name=value, or "" for a listing of neither.
func shelfOf(t *testing.T, sent []string) []string {
	t.Helper()

	shelves := make([]string, 0, len(sent))

	for _, raw := range sent {
		query, err := url.ParseQuery(raw)
		require.NoError(t, err)

		shelf := ""

		for _, name := range []string{"genre", "decade"} {
			if query.Has(name) {
				shelf = name + "=" + query.Get(name)
			}
		}

		shelves = append(shelves, shelf)
	}

	return shelves
}
