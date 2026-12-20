// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServeSearch covers a search's groups:
//   - Artists and albums as directories.
//   - Tracks without their files.
//   - Every group cut to the limit and matched in any case.
//   - A playlist group that gofi leaves out.
//   - A sectionId scoping the search to one music library.
func TestServeSearch(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 1})

	// tests lists each query and the rating keys expected in each group, two at most.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// artists are the rating keys of the artists found.
		artists []string
		// albums are the rating keys of the albums found.
		albums []string
		// tracks are the rating keys of the tracks found.
		tracks []string
	}{
		{name: "every type", query: "4-0", artists: []string{"410"}, albums: []string{"420"}, tracks: []string{"430", "431"}},
		{name: "any case", query: "ALBUM", artists: []string{}, albums: []string{"320", "321"}, tracks: []string{}},
		{name: "limit", query: "track", artists: []string{}, albums: []string{}, tracks: []string{"330", "331"}},
		{name: "no match", query: "nothing", artists: []string{}, albums: []string{}, tracks: []string{}},
		{
			name: "one library", query: "artist&sectionId=4", artists: []string{"410"}, albums: []string{},
			tracks: []string{},
		},
		{name: "other library", query: "4-0&sectionId=3", artists: []string{}, albums: []string{}, tracks: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			found := decode[hubs](t, get(t, fake, "/hubs/search?limit=2&query="+tt.query)).MediaContainer
			require.Len(t, found.Hub, 4)

			assert.Equal(t, tt.artists, keysOf(found.Hub[0].Directory))
			assert.Equal(t, tt.albums, keysOf(found.Hub[1].Directory))
			assert.Equal(t, tt.tracks, keysOf(found.Hub[2].Metadata))
			assert.Equal(t, []string{playlistKey}, keysOf(found.Hub[3].Metadata))

			for _, track := range found.Hub[2].Metadata {
				assert.Empty(t, track.Media, "tracks come without their files")
				assert.NotEmpty(t, track.ParentTitle)
			}
		})
	}
}

// TestServeSearchRefusals covers the searches the fake refuses: no query, and a limit that is
// missing, not a number or none.
func TestServeSearchRefusals(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	for _, target := range []string{
		"/hubs/search?limit=2", "/hubs/search?query=album", "/hubs/search?query=album&limit=x",
		"/hubs/search?query=album&limit=0",
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			status, _ := send(t, fake, http.MethodGet, target, fake.ServerToken())
			assert.Equal(t, http.StatusBadRequest, status)
		})
	}
}

// TestServeSearchNoMusic covers a server with no music answering a search with 404, as a real
// one with no libraries does.
func TestServeSearchNoMusic(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{0, 0})

	status, _ := send(t, fake, http.MethodGet, "/hubs/search?query=album&limit=2", fake.ServerToken())
	assert.Equal(t, http.StatusNotFound, status)
}
