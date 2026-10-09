// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keysOf returns the items' rating keys, in order.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []string: the rating keys, empty for no items.
func keysOf(items []item) []string {
	keys := make([]string, 0, len(items))

	for i := range items {
		keys = append(keys, items[i].RatingKey)
	}

	return keys
}

// TestNewLibrary covers the library's shape: albums newest first, two to an artist with the
// last artist holding the odd one, two tracks to an album with a file each, and an empty music
// library.
func TestNewLibrary(t *testing.T) {
	t.Parallel()

	lib := newLibrary(map[string]int{"3": 3, "4": 0})

	assert.Equal(t, []string{"320", "321", "322"}, keysOf(itemsOf(lib.albums["3"])))
	assert.Empty(t, lib.albums["4"])
	assert.Len(t, lib.all, 2+3+6, "two artists, three albums and six tracks")

	// tests lists each kind of item in the library and how it is built.
	tests := []struct {
		// name names the case.
		name string
		// key is the rating key of the item.
		key string
		// title is the item's title.
		title string
		// parent is the item's parent title.
		parent string
		// children are the rating keys of the item's children.
		children []string
		// leaves is how many tracks the item holds.
		leaves int
	}{
		{name: "artist", key: "310", title: "Artist 3-0", parent: "", children: []string{"320", "321"}, leaves: 4},
		{name: "artist with the odd album", key: "311", title: "Artist 3-1", parent: "", children: []string{"322"}, leaves: 2},
		{name: "album", key: "321", title: "Album 3-1", parent: "Artist 3-0", children: []string{"332", "333"}, leaves: 2},
		{name: "track", key: "333", title: "Track 3-1-2", parent: "Album 3-1", children: []string{}, leaves: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listed, ok := lib.items[tt.key]
			require.True(t, ok)
			assert.Equal(t, tt.title, listed.item.Title)
			assert.Equal(t, tt.parent, listed.item.ParentTitle)
			assert.Equal(t, tt.children, keysOf(itemsOf(listed.children)))
			assert.Equal(t, tt.leaves, listed.item.LeafCount)
		})
	}

	assert.Equal(t, "/library/parts/333/1/file.flac", lib.items["333"].item.Media[0].Part[0].Key)
	assert.Greater(t, lib.items["320"].item.AddedAt, lib.items["321"].item.AddedAt, "newest first")
}

// TestServeAlbums covers a page of a music library's albums with the library's total, a page
// past the end, and the listings the fake refuses: no sort, another sort, or no page.
func TestServeAlbums(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 0})
	albums := "/library/sections/3/all?type=9&sort=addedAt:desc"

	// tests lists each album listing asked for and how the fake answers it.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want are the rating keys of the albums listed.
		want []string
		// status is the HTTP status of the answer.
		status int
	}{
		{name: "page", target: albums + "&X-Plex-Container-Start=1&X-Plex-Container-Size=5", want: []string{"321", "322"}, status: http.StatusOK},
		{name: "past the end", target: albums + "&X-Plex-Container-Start=9&X-Plex-Container-Size=5", want: []string{}, status: http.StatusOK},
		{name: "no sort", target: "/library/sections/3/all?type=9&X-Plex-Container-Start=0&X-Plex-Container-Size=5", want: nil, status: http.StatusBadRequest},
		{name: "another sort", target: "/library/sections/3/all?type=9&sort=titleSort&X-Plex-Container-Start=0&X-Plex-Container-Size=5", want: nil, status: http.StatusBadRequest},
		{name: "no page", target: albums, want: nil, status: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, body := send(t, fake, http.MethodGet, tt.target, fake.ServerToken())
			require.Equal(t, tt.status, status)

			if tt.status != http.StatusOK {
				return
			}

			listed := decode[listing](t, body).MediaContainer
			assert.Equal(t, tt.want, keysOf(listed.Metadata))
			assert.Equal(t, 3, listed.TotalSize)
			assert.Len(t, listed.Metadata, listed.Size)
		})
	}
}

// TestServeChildren covers an artist's albums, an album's tracks with their album, artist and
// year hoisted onto the listing, a track's lack of children, and an item the library does not
// have.
func TestServeChildren(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	artist := decode[listing](t, get(t, fake, "/library/metadata/310/children")).MediaContainer
	assert.Equal(t, []string{"320", "321"}, keysOf(artist.Metadata))
	assert.Equal(t, "Artist 3-0", artist.Metadata[0].ParentTitle, "albums carry their artist")
	assert.Empty(t, artist.ParentTitle)

	album := decode[listing](t, get(t, fake, "/library/metadata/320/children")).MediaContainer
	assert.Equal(t, []string{"330", "331"}, keysOf(album.Metadata))
	assert.Equal(t, "Album 3-0", album.ParentTitle)
	assert.Equal(t, "Artist 3-0", album.GrandparentTitle)
	assert.Equal(t, albumYear, album.ParentYear)
	assert.Empty(t, album.Metadata[0].ParentTitle, "hoisted fields leave the tracks")
	assert.NotEmpty(t, album.Metadata[0].Media, "tracks come with their files")

	track := decode[listing](t, get(t, fake, "/library/metadata/330/children")).MediaContainer
	assert.Empty(t, track.Metadata)

	status, _ := send(t, fake, http.MethodGet, "/library/metadata/399/children", fake.ServerToken())
	assert.Equal(t, http.StatusNotFound, status)

	assert.Equal(t, "Album 3-0", fake.library.items["330"].item.ParentTitle, "the library keeps its own fields")
}

// TestServeItems covers fetching items by rating key: the ones the library has in the order
// asked for, 404 when it has none of them, and 404 for a path below an item.
func TestServeItems(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	// tests lists each set of rating keys asked for and how the fake answers it.
	tests := []struct {
		// name names the case.
		name string
		// target is the path asked for.
		target string
		// want are the rating keys of the items listed, in order.
		want []string
		// status is the HTTP status of the answer.
		status int
	}{
		{name: "some", target: "/library/metadata/331,399,320", want: []string{"331", "320"}, status: http.StatusOK},
		{name: "none", target: "/library/metadata/399,398", want: nil, status: http.StatusNotFound},
		{name: "below an item", target: "/library/metadata/320/related", want: nil, status: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, body := send(t, fake, http.MethodGet, tt.target, fake.ServerToken())
			require.Equal(t, tt.status, status)

			if tt.status != http.StatusOK {
				return
			}

			listed := decode[listing](t, body).MediaContainer
			assert.Equal(t, tt.want, keysOf(listed.Metadata))
			assert.NotEmpty(t, listed.Metadata[0].Media, "tracks come with their files")
		})
	}
}

// TestLabel covers naming items after their type and numbers.
func TestLabel(t *testing.T) {
	t.Parallel()

	// tests lists each type and set of numbers and the label they make.
	tests := []struct {
		// name names the case.
		name string
		// kind is the item type the label starts with.
		kind string
		// want is the label.
		want string
		// numbers are the item's numbers after the library key.
		numbers []int
	}{
		{name: "artist", kind: "Artist", want: "Artist 3-0", numbers: []int{0}},
		{name: "track", kind: "Track", want: "Track 3-12-2", numbers: []int{12, 2}},
		{name: "no numbers", kind: "Album", want: "Album 3", numbers: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, label(tt.kind, "3", tt.numbers...))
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
