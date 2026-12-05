// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// sectionCall lists one page of a music library, as [MediaServer.Albums], [MediaServer.Artists] and
// [MediaServer.AllTracks] do.
type sectionCall = func(server *MediaServer, ctx context.Context, sectionKey string, start, size int) (
	[]Metadata, int, error)

// sectionCalls lists each call that pages through a music library, by name, with albums in
// the default order.
//
// Returns:
//   - map[string]sectionCall: the calls.
func sectionCalls() map[string]sectionCall {
	return map[string]sectionCall{
		"albums": func(server *MediaServer, ctx context.Context, sectionKey string, start, size int) ([]Metadata, int, error) {
			return server.Albums(ctx, sectionKey, &catalog.AlbumQuery{Sort: catalog.SortAdded}, start, size)
		},
		"artists": (*MediaServer).Artists, "tracks": (*MediaServer).AllTracks,
	}
}

// TestAlbumSorts covers the sort parameter each album order sends. The server advertises it for
// its own album sorts, or accepts it in the random order's case. The year sort names the
// title as its tiebreak. A value that names no order is refused before any request.
func TestAlbumSorts(t *testing.T) {
	t.Parallel()

	// tests lists each order and the sort it should send.
	tests := []struct {
		// want is the sort parameter.
		want string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, want: "addedAt:desc"},
		{sort: catalog.SortName, want: "titleSort"},
		{
			sort: catalog.SortArtist,
			want: "artist.titleSort,album.titleSort,album.index,album.id,album.originallyAvailableAt",
		},
		{sort: catalog.SortYear, want: "year,titleSort"},
		{sort: catalog.SortPlays, want: "viewCount:desc"},
		{sort: catalog.SortRandom, want: "random"},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, asked := recordingServer(t)

			_, _, err := server.Albums(t.Context(), "12", &catalog.AlbumQuery{Sort: tt.sort}, 40, 20)
			require.NoError(t, err)

			target := <-asked
			query := target.Query()
			assert.Equal(t, tt.want, query.Get("sort"))
			assert.Equal(t, []string{"9", "40", "20"}, []string{
				query.Get("type"), query.Get("X-Plex-Container-Start"), query.Get("X-Plex-Container-Size"),
			})
		})
	}

	t.Run("unknown order", func(t *testing.T) {
		t.Parallel()

		albums, total, err := refusingServer(t).Albums(t.Context(), "12", &catalog.AlbumQuery{Sort: catalog.AlbumSort(99)}, 0, 20)
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
		assert.Nil(t, albums)
		assert.Zero(t, total)
	})
}

// TestAlbumSortsFake covers the fake listing a library's albums in each order the client asks
// for. The play count order lists them most first with the fake's play counts. A random order
// lists every album once.
func TestAlbumSortsFake(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{4, 0}))

	played, _, err := server.Albums(t.Context(), "3", &catalog.AlbumQuery{Sort: catalog.SortPlays}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"322", "321", "320", "323"}, keysOf(played))
	assert.Equal(t, []int{2, 1, 0}, []int{played[0].ViewCount, played[1].ViewCount, played[2].ViewCount})

	shuffled, total, err := server.Albums(t.Context(), "3", &catalog.AlbumQuery{Sort: catalog.SortRandom}, 0, 10)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"320", "321", "322", "323"}, keysOf(shuffled))
	assert.Equal(t, 4, total)
}

// TestAlbumShelves covers a genre's and a decade's albums of one library. A genre is asked for by
// the tag ID the library keys it with, so the fake's two libraries list their own Trip Hop
// albums. A genre the library does not carry lists none without a listing, and a decade is asked
// for by its first year without a lookup.
func TestAlbumShelves(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 1}))

	// tests lists each listing of a library and what it should list.
	tests := []struct {
		// name names the case.
		name string
		// section is the library's key.
		section string
		// want are the rating keys listed.
		want []string
		// query is the listing.
		query catalog.AlbumQuery
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "genre", section: "3", query: catalog.AlbumQuery{Genre: "Trip Hop", Sort: catalog.SortName},
			want: []string{"320", "321"}, total: 2,
		},
		{name: "same genre", section: "4", query: catalog.AlbumQuery{Genre: "Trip Hop"}, want: []string{"420"}, total: 1},
		{name: "genre of another library", section: "3", query: catalog.AlbumQuery{Genre: "Downtempo"}, want: []string{}},
		{name: "decade", section: "4", query: catalog.AlbumQuery{Decade: 2000}, want: []string{"420"}, total: 1},
		{name: "decade of another library", section: "3", query: catalog.AlbumQuery{Decade: 2000}, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			albums, total, err := server.Albums(t.Context(), tt.section, &tt.query, 0, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.want, keysOf(albums))
			assert.Equal(t, tt.total, total)
		})
	}

	t.Run("decade request", func(t *testing.T) {
		t.Parallel()

		recording, asked := recordingServer(t)

		_, _, err := recording.Albums(t.Context(), "12", &catalog.AlbumQuery{Decade: 1990}, 0, 5)
		require.NoError(t, err)

		target := <-asked
		assert.Equal(t, "/library/sections/12/all", target.Path)
		assert.Equal(t, "1990", target.Query().Get("decade"))
		assert.False(t, target.Query().Has("genre"))
	})

	t.Run("unknown genre", func(t *testing.T) {
		t.Parallel()

		recording, asked := recordingServer(t)

		albums, total, err := recording.Albums(t.Context(), "12", &catalog.AlbumQuery{Genre: "Jazz"}, 0, 5)
		require.NoError(t, err)
		assert.Empty(t, albums)
		assert.Zero(t, total)

		target := <-asked
		assert.Equal(t, "/library/sections/12/genre", target.Path, "the lookup is the one request")
	})

	t.Run("bad page", func(t *testing.T) {
		t.Parallel()

		_, _, err := refusingServer(t).Albums(t.Context(), "12", &catalog.AlbumQuery{Genre: "Jazz"}, 0, 0)
		require.ErrorIs(t, err, errBadPage)
	})
}

// TestSectionPages covers paging through a music library's albums, artists and tracks: a full
// page, a short last page, a page past the end and an empty library, each with the listing's
// total.
func TestSectionPages(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{3, 0}))
	calls := sectionCalls()

	// tests lists each page asked for, of which listing and of which library.
	tests := []struct {
		// name names the case.
		name string
		// call is the listing's call.
		call string
		// section is the key of the music library.
		section string
		// want are the rating keys of the items on the page.
		want []string
		// start is how many items come before the page.
		start int
		// size is the most items the page holds.
		size int
		// total is how many items the listing holds.
		total int
	}{
		{name: "albums", call: "albums", section: "3", want: []string{"320", "321"}, start: 0, size: 2, total: 3},
		{name: "last albums", call: "albums", section: "3", want: []string{"322"}, start: 2, size: 2, total: 3},
		{name: "albums past the end", call: "albums", section: "3", want: []string{}, start: 5, size: 2, total: 3},
		{name: "no albums", call: "albums", section: "4", want: []string{}, start: 0, size: 100, total: 0},
		{name: "artists", call: "artists", section: "3", want: []string{"310"}, start: 0, size: 1, total: 2},
		{name: "last artists", call: "artists", section: "3", want: []string{"311"}, start: 1, size: 5, total: 2},
		{name: "artists past the end", call: "artists", section: "3", want: []string{}, start: 2, size: 1, total: 2},
		{name: "no artists", call: "artists", section: "4", want: []string{}, start: 0, size: 100, total: 0},
		{name: "tracks", call: "tracks", section: "3", want: []string{"330", "331", "332", "333"}, start: 0, size: 4, total: 6},
		{name: "last tracks", call: "tracks", section: "3", want: []string{"334", "335"}, start: 4, size: 4, total: 6},
		{name: "tracks past the end", call: "tracks", section: "3", want: []string{}, start: 6, size: 4, total: 6},
		{name: "no tracks", call: "tracks", section: "4", want: []string{}, start: 0, size: 100, total: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items, total, err := calls[tt.call](server, t.Context(), tt.section, tt.start, tt.size)
			require.NoError(t, err)
			assert.Equal(t, tt.want, keysOf(items))
			assert.Equal(t, tt.total, total)
		})
	}
}

// TestSectionPageQuery covers the one request each listing sends: the library's path, the item
// type, the sort, and the page in the query.
func TestSectionPageQuery(t *testing.T) {
	t.Parallel()

	calls := sectionCalls()

	// tests lists each listing and the item type and sort it asks for.
	tests := []struct {
		// name names the listing's call.
		name string
		// itemType is the item type asked for.
		itemType string
		// sort is the sort asked for.
		sort string
	}{
		{name: "albums", itemType: "9", sort: "addedAt:desc"},
		{name: "artists", itemType: "8", sort: "titleSort"},
		{
			name: "tracks", itemType: "10",
			sort: "artist.titleSort,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort,track.id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, asked := recordingServer(t)

			items, total, err := calls[tt.name](server, t.Context(), "12", 40, 20)
			require.NoError(t, err)
			assert.Empty(t, items)
			assert.Zero(t, total)

			target := <-asked
			query := target.Query()
			assert.Equal(t, "/library/sections/12/all", target.Path)
			assert.Equal(t, tt.itemType, query.Get("type"))
			assert.Equal(t, tt.sort, query.Get("sort"))
			assert.Equal(t, "40", query.Get("X-Plex-Container-Start"))
			assert.Equal(t, "20", query.Get("X-Plex-Container-Size"))
		})
	}
}

// TestAlbumFields covers what a listed album carries: its type, title, artist, year, track
// count, length and when it was added.
func TestAlbumFields(t *testing.T) {
	t.Parallel()

	albums, _, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Albums(t.Context(), "3", &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, 1)
	require.NoError(t, err)
	require.Len(t, albums, 1)

	album := albums[0]
	assert.Equal(t, ItemAlbum, album.Type)
	assert.Equal(t, "Album 3-0", album.Title)
	assert.Equal(t, "Artist 3-0", album.Artist())
	assert.Equal(t, 1998, album.ReleaseYear())
	assert.Equal(t, 2, album.LeafCount)
	assert.Equal(t, 2*time.Minute, album.Length())
	assert.Equal(t, time.Unix(1700000000, 0), album.Added())
}

// TestArtistFields covers what a listed artist carries: its type, name and track count.
func TestArtistFields(t *testing.T) {
	t.Parallel()

	artists, _, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Artists(t.Context(), "3", 0, 1)
	require.NoError(t, err)
	require.Len(t, artists, 1)

	artist := artists[0]
	assert.Equal(t, ItemArtist, artist.Type)
	assert.Equal(t, "Artist 3-0", artist.Artist())
	assert.Equal(t, 2, artist.LeafCount)
}

// TestAllTrackFields covers what a listed track carries without anything hoisted onto the
// listing: its file, number, disc, album, artist, year and length.
func TestAllTrackFields(t *testing.T) {
	t.Parallel()

	tracks, _, err := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0})).AllTracks(t.Context(), "3", 1, 2)
	require.NoError(t, err)
	require.Len(t, tracks, 2, "the page spans two albums")

	for i, track := range tracks {
		key := strconv.Itoa(331 + i)

		assert.Equal(t, ItemTrack, track.Type)
		assert.Equal(t, key, string(track.RatingKey))
		assert.Equal(t, "Album 3-"+strconv.Itoa(i), track.ParentTitle)
		assert.Equal(t, 2-i, track.Index)
		assert.Equal(t, 1, track.ParentIndex)
		assert.Equal(t, "Artist 3-0", track.Artist())
		assert.Equal(t, 1998, track.ReleaseYear())
		assert.Equal(t, time.Minute, track.Length())

		part, ok := track.File()
		require.True(t, ok)
		assert.Equal(t, "/library/parts/"+key+"/1/file.flac", part.Key)
	}
}

// TestSectionPagesIgnoredPaging covers a server that ignores the paging and sends more items
// than asked for: only as many as asked for are returned, with the server's total.
func TestSectionPagesIgnoredPaging(t *testing.T) {
	t.Parallel()

	server := cannedServer(t, http.StatusOK, `{"MediaContainer":{"totalSize":3,"Metadata":[
		{"ratingKey":"1"},{"ratingKey":"2"},{"ratingKey":"3"}]}}`)

	for name, call := range sectionCalls() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			items, total, err := call(server, t.Context(), "3", 0, 2)
			require.NoError(t, err)
			assert.Equal(t, []string{"1", "2"}, keysOf(items))
			assert.Equal(t, 3, total)
		})
	}
}

// TestSectionPageRefusals covers pages that start before the first item or hold none being
// refused before any request. Some servers read a page of none as no limit, which is slow on a
// large library.
func TestSectionPageRefusals(t *testing.T) {
	t.Parallel()

	server := refusingServer(t)

	// tests lists each page the client refuses.
	tests := []struct {
		// name names the case.
		name string
		// start is how many items come before the page.
		start int
		// size is the most items the page holds.
		size int
	}{
		{name: "before the first", start: -1, size: 1},
		{name: "none", start: 0, size: 0},
		{name: "negative size", start: 0, size: -1},
	}

	for name, call := range sectionCalls() {
		for _, tt := range tests {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				t.Parallel()

				_, _, err := call(server, t.Context(), "3", tt.start, tt.size)
				require.ErrorIs(t, err, errBadPage)
			})
		}
	}
}

// TestAlbumOrderReversed covers each album order's sort parameter run the other way: the first
// field takes the other direction and the tiebreaks stay. The random order is refused that way.
func TestAlbumOrderReversed(t *testing.T) {
	t.Parallel()

	for sort, want := range map[catalog.AlbumSort]string{
		catalog.SortAdded: "addedAt", catalog.SortName: "titleSort:desc",
		catalog.SortArtist: "artist.titleSort:desc,album.titleSort,album.index,album.id,album.originallyAvailableAt",
		catalog.SortYear:   "year:desc,titleSort", catalog.SortPlays: "viewCount",
	} {
		got, err := albumOrder(&catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: sort, Reversed: true,
		})
		require.NoError(t, err, sort.String())
		assert.Equal(t, want, got, sort.String())
	}

	_, err := albumOrder(&catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortRandom, Reversed: true,
	})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}
