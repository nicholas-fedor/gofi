// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestJellyfinListings covers pages of the album artists and of every track, each one request
// that carries the page and asks for the listing's total, the totals, and the refusals, which
// send nothing.
func TestJellyfinListings(t *testing.T) {
	t.Parallel()

	// tests lists each page asked of a server holding three albums by two album artists.
	tests := []struct {
		// list asks the server for the page and returns the Refs on it and the listing's total.
		list func(t *testing.T, server *jellyfinServer, query sources.ListQuery) ([]string, int, error)
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// name names the case.
		name string
		// path is the API path the page is asked of.
		path string
		// want are the Refs on the page.
		want []string
		// query is the page asked for.
		query sources.ListQuery
		// total is how many entries the listing holds.
		total int
	}{
		{
			name: "first page of artists", list: jellyfinArtistRefs, path: "/Artists/AlbumArtists",
			query: sources.ListQuery{Offset: 0, Limit: 1}, want: []string{"r0"}, total: 2,
		},
		{
			name: "short last page of artists", list: jellyfinArtistRefs, path: "/Artists/AlbumArtists",
			query: sources.ListQuery{Offset: 1, Limit: 5}, want: []string{"r1"}, total: 2,
		},
		{
			name: "past the artists", list: jellyfinArtistRefs, path: "/Artists/AlbumArtists",
			query: sources.ListQuery{Offset: 4, Limit: 5}, want: []string{}, total: 2,
		},
		{
			name: "page of tracks", list: jellyfinTrackRefs, path: "/Items",
			query: sources.ListQuery{Offset: 1, Limit: 3}, want: []string{"t0-2", "t1-1", "t1-2"}, total: 6,
		},
		{
			name: "short last page of tracks", list: jellyfinTrackRefs, path: "/Items",
			query: sources.ListQuery{Offset: 5, Limit: 3}, want: []string{"t2-2"}, total: 6,
		},
		{
			name: "artists with a negative offset", list: jellyfinArtistRefs,
			query: sources.ListQuery{Offset: -1, Limit: 3}, wantErr: sources.ErrBadListQuery,
		},
		{
			name: "empty page of tracks", list: jellyfinTrackRefs,
			query: sources.ListQuery{Offset: 0, Limit: 0}, wantErr: sources.ErrBadListQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, jellyfinToken)

			got, total, err := tt.list(t, server, tt.query)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.total(), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.total, total)
			require.Equal(t, 1, count.total(), "a page is one request")

			sent, err := url.ParseQuery(count.sent(tt.path)[0])
			require.NoError(t, err)
			assert.Equal(t, [2]string{strconv.Itoa(tt.query.Offset), strconv.Itoa(tt.query.Limit)},
				[2]string{sent.Get("StartIndex"), sent.Get("Limit")})
		})
	}
}

// TestJellyfinListingsCarryKey covers a listed artist and a listed track carrying the source
// key and their details. The track listing asks for no streams, so a track's format is the
// codec its container names, without a bitrate. Its normalization gains need no streams, so it
// carries them.
func TestJellyfinListingsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 1}, jellyfinToken)

	artists, err := server.Artists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Artist{{Source: jellyfinKey, Ref: "r0", Name: "Artist 0", Albums: 0}}, artists.Items)

	tracks, err := server.Tracks(t.Context(), sources.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{{
		Source: jellyfinKey, Ref: "t0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0", Genre: "Trip Hop",
		AlbumRef: "j0", Format: playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: jellyfinGain,
		Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
	}}, tracks.Items)
}

// jellyfinArtistRefs asks a server for a page of its album artists.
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
func jellyfinArtistRefs(t *testing.T, server *jellyfinServer, query sources.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Artists(t.Context(), query)

	return artistRefs(page.Items), page.Total, err
}

// jellyfinTrackRefs asks a server for a page of its tracks.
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
func jellyfinTrackRefs(t *testing.T, server *jellyfinServer, query sources.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Tracks(t.Context(), query)

	return trackRefs(page.Items), page.Total, err
}
