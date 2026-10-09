// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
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
//   - size: the most items the page holds.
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
// total: artists by title, albums newest first, and tracks by artist, album and track number,
// as well as a page past the end and an empty library.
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

// TestServeListingTracks covers what a listed track carries: its file, and its own album,
// artist and year, which a page spanning albums cannot hoist.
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
		assert.Equal(t, albumYear, track.ParentYear)
		require.Len(t, track.Media, 1)
		assert.Equal(t, "/library/parts/"+want.key+"/1/file.flac", track.Media[0].Part[0].Key)
	}
}

// TestServeListingRefusals covers the listings the fake refuses: no sort, a sort other than the
// one gofi asks for, no page, and an item type it does not list.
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
		{name: "albums by title", target: listingTarget("3", albumType, byTitle, 0, 5)},
		{name: "artists newest first", target: listingTarget("3", artistType, newestFirst, 0, 5)},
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

// TestPaging covers reading a listing's page, and refusing one that is missing, not a number,
// starts before the first item, or holds none.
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
