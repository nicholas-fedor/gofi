// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
)

// summary describes groups of search results as their type and rating keys, such as
// "album 321".
//
// Parameters:
//   - hubs: the groups.
//
// Returns:
//   - []string: one line for each group, empty for no groups.
func summary(hubs []Hub) []string {
	lines := make([]string, 0, len(hubs))

	for _, hub := range hubs {
		lines = append(lines, strings.Join(append([]string{hub.Type}, keysOf(hub.Metadata)...), " "))
	}

	return lines
}

// TestSearch covers searching one music library. The artist, album and track groups with results
// come in that order. They are matched in any case and cut to the limit, and the other library's
// items are left out. Empty groups and other types are left out.
func TestSearch(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 1}))

	// tests lists each library, query and limit and the groups the search should find.
	tests := []struct {
		// name names the case.
		name string
		// section is the music library's key.
		section string
		// query is the search text.
		query string
		// want summarizes each group found, as its type then its rating keys.
		want []string
		// limit is the most results in each group.
		limit int
	}{
		{name: "album and its tracks", section: "3", query: "3-1", want: []string{"album 321", "track 332 333"}, limit: 10},
		{name: "any case", section: "3", query: "ARTIST", want: []string{"artist 310"}, limit: 10},
		{name: "other library", section: "4", query: "ARTIST", want: []string{"artist 410"}, limit: 10},
		{name: "every type", section: "4", query: "4-0", want: []string{"artist 410", "album 420", "track 430 431"}, limit: 10},
		{name: "not in the library", section: "3", query: "4-0", want: []string{}, limit: 10},
		{name: "trimmed", section: "4", query: "  4-0-2 ", want: []string{"track 431"}, limit: 10},
		{name: "limit", section: "3", query: "track", want: []string{"track 330"}, limit: 1},
		{name: "no match", section: "3", query: "nothing", want: []string{}, limit: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hubs, err := server.Search(t.Context(), tt.section, tt.query, tt.limit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, summary(hubs))
		})
	}
}

// TestSearchTracks covers the tracks a search finds coming without their files, which
// [MediaServer.Metadata] then fills in by rating key.
func TestSearchTracks(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0}))
	ctx := t.Context()

	hubs, err := server.Search(ctx, "3", "track 3-0-2", 5)
	require.NoError(t, err)
	require.Equal(t, []string{"track 331"}, summary(hubs))

	found := hubs[0].Metadata[0]
	assert.Equal(t, "Album 3-0", found.ParentTitle)
	assert.Equal(t, "Artist 3-0", found.Artist())

	_, ok := found.File()
	assert.False(t, ok, "search results come without their files")

	full, err := server.Metadata(ctx, []string{string(found.RatingKey)})
	require.NoError(t, err)
	require.Len(t, full, 1)

	part, ok := full[0].File()
	require.True(t, ok)
	assert.Equal(t, "/library/parts/331/1/file.flac", part.Key)
}

// TestSearchAsksNothing covers searches that send no request. A blank query has nothing to
// find, and a limit of none and a library key that is not all digits are refused.
func TestSearchAsksNothing(t *testing.T) {
	t.Parallel()

	server := refusingServer(t)

	hubs, err := server.Search(t.Context(), "3", " \t", 10)
	require.NoError(t, err)
	assert.Empty(t, hubs)

	_, err = server.Search(t.Context(), "3", "angel", 0)
	require.ErrorIs(t, err, errBadPage)

	_, err = server.Search(t.Context(), "3&x=1", "angel", 10)
	require.Error(t, err)
}

// TestSearchNothingToSearch covers a server with no music answering a search with 404, which
// means no results rather than a failure.
func TestSearchNothingToSearch(t *testing.T) {
	t.Parallel()

	hubs, err := newFakeServer(t, plextest.New(t, 0, [2]int{0, 0})).Search(t.Context(), "3", "angel", 10)
	require.NoError(t, err)
	assert.Empty(t, hubs)
}

// TestSearchFailure covers a server error failing the search.
func TestSearchFailure(t *testing.T) {
	t.Parallel()

	_, err := cannedServer(t, http.StatusInternalServerError, "").Search(t.Context(), "3", "angel", 10)
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestMetadata covers fetching items by rating key in one request: tracks come with their
// files, and keys the server does not have are left out, down to none at all.
func TestMetadata(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))

	// tests lists each set of rating keys asked for.
	tests := []struct {
		// name names the case.
		name string
		// keys are the rating keys asked for.
		keys []string
		// want are the rating keys of the items returned, in order.
		want []string
	}{
		{name: "tracks and an album", keys: []string{"331", "320", "333"}, want: []string{"331", "320", "333"}},
		{name: "unknown left out", keys: []string{"399", "330"}, want: []string{"330"}},
		{name: "none known", keys: []string{"399"}, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items, err := server.Metadata(t.Context(), tt.keys)
			require.NoError(t, err)
			assert.Equal(t, tt.want, keysOf(items))

			for _, item := range items {
				_, ok := item.File()
				assert.Equal(t, item.Type == ItemTrack, ok, "tracks come with their files")
			}
		})
	}
}

// TestMetadataNoKeys covers asking for no items, which sends no request.
func TestMetadataNoKeys(t *testing.T) {
	t.Parallel()

	items, err := refusingServer(t).Metadata(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, items)
}

// TestMetadataFailure covers a server error failing the request.
func TestMetadataFailure(t *testing.T) {
	t.Parallel()

	_, err := cannedServer(t, http.StatusInternalServerError, "").Metadata(t.Context(), []string{"330"})
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestMusicHubs covers keeping the artist, album and track groups that have results, each cut
// to the limit. Directories join the results, and results without a rating key are left out.
func TestMusicHubs(t *testing.T) {
	t.Parallel()

	hubs := []searchHub{
		{Type: "playlist", Metadata: []Metadata{{RatingKey: "1"}}},
		{Type: ItemArtist, Directory: []Metadata{{RatingKey: "2"}, {RatingKey: "3"}}},
		{Type: ItemAlbum},
		{Type: "mixed", Metadata: []Metadata{{RatingKey: "4"}}},
		{Type: ItemTrack, Metadata: []Metadata{{RatingKey: "5"}, {RatingKey: ""}, {RatingKey: "6"}, {RatingKey: "7"}}},
	}

	assert.Equal(t, []string{"artist 2 3", "track 5 6"}, summary(musicHubs(hubs, 2)))
}
