// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestServerListings covers the walk of the artist and track listings across two music
// libraries: pages that start in either, cross from one to the next or run past the end, each
// library asked once per page for the listing's item type, with its place in the page carried
// over from the counts before it, the total summed, and the refusals, which send nothing.
func TestServerListings(t *testing.T) {
	t.Parallel()

	// tests lists each page asked of a server whose libraries hold three and two albums: two
	// artists and six tracks in the first, one artist and four tracks in the second.
	tests := []struct {
		// list asks the server for the page and returns the Refs on it and the listing's total.
		list func(t *testing.T, server *server, query sources.ListQuery) ([]string, int, error)
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// name names the case.
		name string
		// itemType is the item type every library listing asks for.
		itemType string
		// want are the Refs on the page.
		want []string
		// first is the start and size of each listing of the first library.
		first [][2]string
		// second is the start and size of each listing of the second library.
		second [][2]string
		// query is the page asked for.
		query sources.ListQuery
		// total is how many entries the listing holds.
		total int
	}{
		{
			name: "first page of artists", list: plexArtistRefs, itemType: "8",
			query: sources.ListQuery{Offset: 0, Limit: 2}, want: []string{"310", "311"}, total: 3,
			first: [][2]string{{"0", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "artists across the libraries", list: plexArtistRefs, itemType: "8",
			query: sources.ListQuery{Offset: 1, Limit: 2}, want: []string{"311", "410"}, total: 3,
			first: [][2]string{{"1", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "artists in the second library", list: plexArtistRefs, itemType: "8",
			query: sources.ListQuery{Offset: 2, Limit: 5}, want: []string{"410"}, total: 3,
			first: [][2]string{{"2", "5"}}, second: [][2]string{{"0", "5"}},
		},
		{
			name: "past the artists", list: plexArtistRefs, itemType: "8",
			query: sources.ListQuery{Offset: 9, Limit: 2}, want: []string{}, total: 3,
			first: [][2]string{{"9", "2"}}, second: [][2]string{{"7", "2"}},
		},
		{
			name: "tracks across the libraries", list: plexTrackRefs, itemType: "10",
			query: sources.ListQuery{Offset: 4, Limit: 4},
			want: []string{
				"/library/parts/334/1/file.flac", "/library/parts/335/1/file.flac",
				"/library/parts/430/1/file.flac", "/library/parts/431/1/file.flac",
			},
			total: 10, first: [][2]string{{"4", "4"}}, second: [][2]string{{"0", "2"}},
		},
		{
			name: "last tracks", list: plexTrackRefs, itemType: "10",
			query: sources.ListQuery{Offset: 9, Limit: 4}, want: []string{"/library/parts/433/1/file.flac"},
			total: 10, first: [][2]string{{"9", "4"}}, second: [][2]string{{"3", "4"}},
		},
		{
			name: "artists with a negative offset", list: plexArtistRefs,
			query: sources.ListQuery{Offset: -1, Limit: 2}, wantErr: sources.ErrBadListQuery,
			first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "empty page of tracks", list: plexTrackRefs,
			query: sources.ListQuery{Offset: 0, Limit: 0}, wantErr: sources.ErrBadListQuery,
			first: [][2]string{}, second: [][2]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := countedServer(t, [2]int{3, 2})

			got, total, err := tt.list(t, server, tt.query)
			assert.Equal(t, tt.first, pageAt(t, count, plexFirst))
			assert.Equal(t, tt.second, pageAt(t, count, plexSecond))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.calls(plexSections), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.total, total)
			assert.Equal(t, 1, count.calls(plexSections), "listing.Convert page lists the libraries once")

			for _, sent := range append(count.sent(plexFirst), count.sent(plexSecond)...) {
				query, parseErr := url.ParseQuery(sent)
				require.NoError(t, parseErr)
				assert.Equal(t, tt.itemType, query.Get("type"))
			}
		})
	}
}

// TestServerListingsCarryKey covers a listed artist and a listed track carrying the source key:
// the artist with its rating key as its ref, which selects its albums, and no album count, and
// the track with its file's part key as its ref, its own album, the album's rating key, artist
// and year, its disc and track numbers, and the codec its encoding names.
func TestServerListingsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := countedServer(t, [2]int{0, 1})
	ctx := t.Context()

	artists, err := server.Artists(ctx, sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Artist{{Source: plexKey, Ref: "410", Name: "Artist 4-0", Albums: 0}}, artists.Items)

	albums, err := server.Albums(ctx, sources.AlbumQuery{Artist: artists.Items[0].Ref, Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []string{"420"}, refs(albums.Items))

	tracks, err := server.Tracks(ctx, sources.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{{
		Source: plexKey, Ref: "/library/parts/431/1/file.flac", Title: "Track 4-0-2", Artist: "Artist 4-0",
		Album: "Album 4-0", AlbumRef: "420", Format: plexListed, Year: 1998, Disc: 1, Number: 2,
		Duration: time.Minute,
	}}, tracks.Items)
	assert.Equal(t, 2, tracks.Total)
}

// TestServerListingFailures covers a library that cannot be listed failing the whole page, with
// an error that says what was being listed.
func TestServerListingFailures(t *testing.T) {
	t.Parallel()

	server, count := countedServer(t, [2]int{3, 2})
	count.refuse(plexSecond)

	_, err := server.Artists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.ErrorContains(t, err, "list artists")

	_, err = server.Tracks(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.ErrorContains(t, err, "list tracks")
}

// plexArtistRefs asks a server for a page of its artists.
//
// Parameters:
//   - t: the test.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - []string: the Refs of the artists on the page.
//   - int: the listing's total.
//   - error: the listing's failure.
func plexArtistRefs(t *testing.T, server *server, query sources.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Artists(t.Context(), query)

	return artistRefs(page.Items), page.Total, err
}

// plexTrackRefs asks a server for a page of its tracks.
//
// Parameters:
//   - t: the test.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - []string: the Refs of the tracks on the page.
//   - int: the listing's total.
//   - error: the listing's failure.
func plexTrackRefs(t *testing.T, server *server, query sources.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Tracks(t.Context(), query)

	return trackRefs(page.Items), page.Total, err
}
