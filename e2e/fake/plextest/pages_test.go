// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listingTarget returns the path and query of one page of a music library's listing.
//
// Parameters:
//   - section: the music library's key.
//   - itemType: the item type of the listing.
//   - sort: the sort asked for, or "" for none.
//   - start: how many items come before the page.
//   - size: the most items the page lists.
//
// Returns:
//   - string: the path and query.
func listingTarget(section, itemType, sort string, start, size int) string {
	query := url.Values{
		"type":                   {itemType},
		"X-Plex-Container-Start": {strconv.Itoa(start)},
		"X-Plex-Container-Size":  {strconv.Itoa(size)},
	}

	if sort != "" {
		query.Set("sort", sort)
	}

	return "/library/sections/" + section + "/all?" + query.Encode()
}

// TestServeListing covers a page of each of a music library's listings with the listing's
// total: artists by title, albums newest first, and tracks by artist, album and track number.
// It also covers a page past the end and an empty library.
func TestServeListing(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 0})

	// tests lists each page asked for and what the fake lists.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want are the rating keys of the items listed.
		want []string
		// total is how many items the whole listing holds.
		total int
	}{
		{name: "artists", target: listingTarget("3", artistType, byTitle, 1, 5), want: []string{"311"}, total: 2},
		{name: "albums", target: listingTarget("3", albumType, newestFirst, 1, 5), want: []string{"321", "322"}, total: 3},
		{
			name: "tracks", target: listingTarget("3", trackType, byAlbumArtist, 1, 3),
			want: []string{"331", "332", "333"}, total: 6,
		},
		{name: "artists past the end", target: listingTarget("3", artistType, byTitle, 2, 5), want: []string{}, total: 2},
		{name: "albums past the end", target: listingTarget("3", albumType, newestFirst, 9, 5), want: []string{}, total: 3},
		{name: "tracks past the end", target: listingTarget("3", trackType, byAlbumArtist, 6, 1), want: []string{}, total: 6},
		{name: "empty library", target: listingTarget("4", trackType, byAlbumArtist, 0, 5), want: []string{}, total: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listed := decode[listing](t, get(t, fake, tt.target)).MediaContainer
			assert.Equal(t, tt.want, keysOf(listed.Metadata))
			assert.Equal(t, tt.total, listed.TotalSize)
			assert.Len(t, listed.Metadata, listed.Size)
		})
	}
}

// TestServeListingTracks covers a listed track's file and its own album, artist and year, which
// a page spanning albums cannot hoist.
func TestServeListingTracks(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	listed := decode[listing](t, get(t, fake, listingTarget("3", trackType, byAlbumArtist, 1, 2))).MediaContainer
	require.Equal(t, []string{"331", "332"}, keysOf(listed.Metadata))
	assert.Empty(t, listed.ParentTitle, "nothing is hoisted")

	// wants lists each listed track's album and rating key, in order.
	wants := []struct {
		// album is the track's album.
		album string
		// key is the track's rating key.
		key string
	}{
		{album: "Album 3-0", key: "331"},
		{album: "Album 3-1", key: "332"},
	}

	for i, want := range wants {
		track := listed.Metadata[i]
		assert.Equal(t, want.album, track.ParentTitle)
		assert.Equal(t, "Artist 3-0", track.GrandparentTitle)
		assert.Equal(t, sectionYears["3"], track.ParentYear)
		require.Len(t, track.Media, 1)
		assert.Equal(t, "/library/parts/"+want.key+"/1/file.flac", track.Media[0].Part[0].Key)
	}
}

// albumKeys returns the rating keys of albums of music library 3, by their numbers.
//
// Parameters:
//   - numbers: the albums' numbers, in order.
//
// Returns:
//   - []string: the rating keys.
func albumKeys(numbers ...int) []string {
	keys := make([]string, 0, len(numbers))

	for _, number := range numbers {
		keys = append(keys, "32"+strconv.Itoa(number))
	}

	return keys
}

// TestServeListingAlbumSorts covers albums listing in each of the album sorts that gofi
// requests. Titles compare as bytes, so Album 3-10 lists before Album 3-2. With eleven artists,
// Artist 3-10 lists before Artist 3-2. Every album has the same year, and the year sort then
// orders them by title. Play counts cycle through 0, 1 and 2, and ties keep the newest first. A
// random listing has every album once.
func TestServeListingAlbumSorts(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{22, 0})

	byTitles := albumKeys(0, 1, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 2, 20, 21, 3, 4, 5, 6, 7, 8, 9)

	// tests lists each sort and the albums it lists.
	tests := []struct {
		// sort is the sort asked for.
		sort string
		// want are the rating keys listed.
		want []string
	}{
		{sort: newestFirst, want: albumKeys(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21)},
		{sort: byTitle, want: byTitles},
		{
			sort: byArtistAlbums,
			want: albumKeys(0, 1, 2, 3, 20, 21, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19),
		},
		{sort: oldestFirst, want: byTitles},
		{sort: mostPlayed, want: albumKeys(2, 5, 8, 11, 14, 17, 20, 1, 4, 7, 10, 13, 16, 19, 0, 3, 6, 9, 12, 15, 18, 21)},
	}

	for _, tt := range tests {
		t.Run(tt.sort, func(t *testing.T) {
			t.Parallel()

			listed := decode[listing](t, get(t, fake, listingTarget("3", albumType, tt.sort, 0, 50))).MediaContainer
			assert.Equal(t, tt.want, keysOf(listed.Metadata))
			assert.Equal(t, 22, listed.TotalSize)
		})
	}

	t.Run(shuffled, func(t *testing.T) {
		t.Parallel()

		listed := decode[listing](t, get(t, fake, listingTarget("3", albumType, shuffled, 0, 50))).MediaContainer
		assert.ElementsMatch(t, byTitles, keysOf(listed.Metadata))
		assert.Equal(t, 22, listed.TotalSize)
	})

	t.Run("play counts", func(t *testing.T) {
		t.Parallel()

		listed := decode[listing](t, get(t, fake, listingTarget("3", albumType, newestFirst, 0, 3))).MediaContainer
		require.Len(t, listed.Metadata, 3)
		assert.Equal(t, []int{0, 1, 2}, []int{
			listed.Metadata[0].ViewCount, listed.Metadata[1].ViewCount, listed.Metadata[2].ViewCount,
		})
	})
}

// TestServeListingArtistAndTrackSorts covers the artist sorts, by title and by when the server
// added each, either way, and every track sort the client asks for, each listing every item once
// with the listing's total. Run the other way, a sort lists the items it lists the same as before
// in the other order.
func TestServeListingArtistAndTrackSorts(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{4, 0})

	keys := func(kind, sort string) []string {
		return keysOf(decode[listing](t, get(t, fake, listingTarget("3", kind, sort, 0, 50))).MediaContainer.Metadata)
	}

	byTitle := keys(artistType, "titleSort")
	backward := keys(artistType, "titleSort:desc")
	slices.Reverse(backward)
	assert.Equal(t, byTitle, backward)

	newest, oldest := keys(artistType, newestFirst), keys(artistType, "addedAt")
	assert.ElementsMatch(t, byTitle, newest)
	assert.ElementsMatch(t, newest, oldest)

	every := keys(trackType, byAlbumArtist)
	for sort := range trackSorts {
		assert.ElementsMatch(t, every, keys(trackType, sort), sort)
	}
}

// TestServeListingRefusals covers the listings the fake refuses: no sort, a sort other than the
// ones gofi requests, no page, and an item type it does not list.
func TestServeListingRefusals(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 0})

	// tests lists each listing the fake refuses.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
	}{
		{name: "no sort", target: listingTarget("3", albumType, "", 0, 5)},
		{name: "albums in the track sort", target: listingTarget("3", albumType, byAlbumArtist, 0, 5)},
		{name: "albums newest last", target: listingTarget("3", albumType, "addedAt", 0, 5)},
		{name: "artists by plays", target: listingTarget("3", artistType, mostPlayed, 0, 5)},
		{name: "tracks by title", target: listingTarget("3", trackType, byTitle, 0, 5)},
		{name: "a page of none", target: listingTarget("3", trackType, byAlbumArtist, 0, 0)},
		{name: "no page", target: "/library/sections/3/all?type=9&sort=addedAt:desc"},
		{name: "playlists", target: listingTarget("3", "15", byTitle, 0, 5)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, _ := send(t, fake, http.MethodGet, tt.target, fake.ServerToken())
			assert.Equal(t, http.StatusBadRequest, status)
		})
	}
}

// TestPaging covers reading a listing's page. It also covers refusing a page that is missing or
// not a number, or that starts before the first item or has no items.
func TestPaging(t *testing.T) {
	t.Parallel()

	// tests lists each page query and how paging reads it.
	tests := []struct {
		// name names the case.
		name string
		// query is the request's query string.
		query string
		// start is how many items to skip.
		start int
		// size is the most items to list.
		size int
		// ok is whether the page is one the fake answers.
		ok bool
	}{
		{name: "page", query: "X-Plex-Container-Start=5&X-Plex-Container-Size=10", start: 5, size: 10, ok: true},
		{name: "missing", query: "", start: 0, size: 0, ok: false},
		{name: "not a number", query: "X-Plex-Container-Start=x&X-Plex-Container-Size=10", start: 0, size: 0, ok: false},
		{name: "before the first", query: "X-Plex-Container-Start=-1&X-Plex-Container-Size=10", start: 0, size: 0, ok: false},
		{name: "none", query: "X-Plex-Container-Start=0&X-Plex-Container-Size=0", start: 0, size: 0, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start, size, ok := paging(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+tt.query, http.NoBody))
			require.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.start, start)
			assert.Equal(t, tt.size, size)
		})
	}
}
