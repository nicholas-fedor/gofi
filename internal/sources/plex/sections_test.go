// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// sectionCall lists one page of a music library, as [Server.Albums], [Server.Artists] and
// [Server.AllTracks] do.
type sectionCall = func(server *Server, ctx context.Context, sectionKey string, start, size int) (
	[]Metadata, int, error)

// sectionCalls lists each call that pages through a music library, by name.
//
// Returns:
//   - map[string]sectionCall: the calls.
func sectionCalls() map[string]sectionCall {
	return map[string]sectionCall{"albums": (*Server).Albums, "artists": (*Server).Artists, "tracks": (*Server).AllTracks}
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

	albums, _, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Albums(t.Context(), "3", 0, 1)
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
				require.ErrorIs(t, err, ErrBadPage)
			})
		}
	}
}
