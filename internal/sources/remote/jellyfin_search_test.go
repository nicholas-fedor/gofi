// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// TestJellyfinSearch covers the three searches finding album artists, albums and tracks that
// carry the source key, albums with their genres and added dates and tracks with their formats,
// a blank query sending nothing, and a refused token failing the search.
func TestJellyfinSearch(t *testing.T) {
	t.Parallel()

	server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, jellyfinToken)
	ctx := t.Context()

	results, err := server.Search(ctx, "1", 2)
	require.NoError(t, err)
	assert.Equal(t, sources.Results{
		Artists: []sources.Artist{{Source: jellyfinKey, Ref: "r1", Name: "Artist 1", Albums: 0}},
		Albums: []sources.Album{{
			Source: jellyfinKey, Ref: "j1", Title: "Album 1", Artist: "Artist 0", Genre: "Trip Hop",
			Added: jellyfinAdded, Year: 2001, Tracks: 0, Duration: 2 * time.Minute,
		}},
		Tracks: []sources.Track{
			{
				Source: jellyfinKey, Ref: "t0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0",
				AlbumRef: "j0", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
			{
				Source: jellyfinKey, Ref: "t1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
				AlbumRef: "j1", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
		},
	}, results)
	assert.Equal(t, 3, count.total(), "one request for listing.Convert kind")

	results, err = server.Search(ctx, "  ", 2)
	require.NoError(t, err)
	assert.Empty(t, results.Artists)
	assert.Empty(t, results.Albums)
	assert.Empty(t, results.Tracks)
	assert.Equal(t, 3, count.total(), "a blank query sends no request")

	refused, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, "wrong")

	_, err = refused.Search(ctx, "1", 2)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)
}

// TestJellyfinSearchKind covers a search of one kind sending the one request of that kind, the
// album artists' or the items' of the kind's type, and every kind sending all three.
func TestJellyfinSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind with the requests it sends, as their paths and the item types they
	// ask for, and how many artists, albums and tracks the search finds.
	tests := []struct {
		name  string
		kind  search.Kind
		sent  map[string][]string
		found []int
	}{
		{
			name: "artists", kind: search.KindArtists, found: []int{1, 0, 0},
			sent: map[string][]string{"/Artists/AlbumArtists": {""}},
		},
		{
			name: "albums", kind: search.KindAlbums, found: []int{0, 1, 0},
			sent: map[string][]string{"/Items": {"MusicAlbum"}},
		},
		{
			name: "tracks", kind: search.KindTracks, found: []int{0, 0, 2},
			sent: map[string][]string{"/Items": {"Audio"}},
		},
		{
			name: "every kind", kind: search.KindAll, found: []int{1, 1, 2},
			sent: map[string][]string{"/Artists/AlbumArtists": {""}, "/Items": {"Audio", "MusicAlbum"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, jellyfinToken)

			results, err := server.SearchKind(t.Context(), "1", tt.kind, 2)
			require.NoError(t, err)
			found := []int{len(results.Artists), len(results.Albums), len(results.Tracks)}
			assert.Equal(t, tt.found, found)

			sent, requests := map[string][]string{}, 0

			for path := range tt.sent {
				requests += len(tt.sent[path])

				for _, query := range count.sent(path) {
					params, parseErr := url.ParseQuery(query)
					require.NoError(t, parseErr)

					sent[path] = append(sent[path], params.Get("IncludeItemTypes"))
				}

				assert.ElementsMatch(t, tt.sent[path], sent[path], "the requests to %s", path)
			}

			assert.Equal(t, requests, count.total(), "one request for listing.Convert kind asked")
		})
	}
}
