// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestServerSearch covers the three searches finding album artists, albums and tracks that
// carry the source key. Albums carry their genres and added dates, and tracks carry their
// formats. A blank query sends nothing, and a refused token fails the search.
func TestServerSearch(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)
	ctx := t.Context()

	results, err := server.Search(ctx, "1", catalog.KindAll, 2)
	require.NoError(t, err)
	assert.Equal(t, catalog.Results{
		Artists: []catalog.Artist{{Source: serverKey, Ref: "r1", Name: "Artist 1", Albums: 0}},
		Albums: []catalog.Album{{
			Source: serverKey, Ref: "j1", Title: "Album 1", Artist: "Artist 0", ArtistRef: "r0", Genre: "Trip Hop",
			Added: fakeAdded, Year: 2001, Tracks: 0, Duration: 2 * time.Minute,
		}},
		Tracks: []catalog.Track{
			{
				Source: serverKey, Ref: "t0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0",
				AlbumRef: "j0", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
			{
				Source: serverKey, Ref: "t1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
				AlbumRef: "j1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
		},
	}, results)
	assert.Equal(t, 3, count.total(), "one request for each kind")

	results, err = server.Search(ctx, "  ", catalog.KindAll, 2)
	require.NoError(t, err)
	assert.Empty(t, results.Artists)
	assert.Empty(t, results.Albums)
	assert.Empty(t, results.Tracks)
	assert.Equal(t, 3, count.total(), "a blank query sends no request")

	refused, _ := connected(t, jellyfintest.Catalog{Albums: 3}, "wrong")

	_, err = refused.Search(ctx, "1", catalog.KindAll, 2)
	require.ErrorIs(t, err, source.ErrSignIn)

	const refusal = "the server refused the user name, password or token"

	assert.Contains(t, []string{
		"search artists: /Artists/AlbumArtists: " + refusal, "search albums: /Items: " + refusal,
		"search tracks: /Items: " + refusal,
	}, err.Error(), "the first of the requests sent at once to fail")
}

// TestServerSearchKind covers a search of one kind sending the one request of that kind. That
// is the album artists' request or the items' request of the kind's type. A search of every
// kind sends all three.
func TestServerSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind with the requests it sends, as their paths and the item types they
	// ask for. It also lists how many artists, albums and tracks the search finds.
	tests := []struct {
		name  string
		kind  catalog.Kind
		sent  map[string][]string
		found []int
	}{
		{
			name: "artists", kind: catalog.KindArtists, found: []int{1, 0, 0},
			sent: map[string][]string{"/Artists/AlbumArtists": {""}},
		},
		{
			name: "albums", kind: catalog.KindAlbums, found: []int{0, 1, 0},
			sent: map[string][]string{"/Items": {"MusicAlbum"}},
		},
		{
			name: "tracks", kind: catalog.KindTracks, found: []int{0, 0, 2},
			sent: map[string][]string{"/Items": {"Audio"}},
		},
		{
			name: "every kind", kind: catalog.KindAll, found: []int{1, 1, 2},
			sent: map[string][]string{"/Artists/AlbumArtists": {""}, "/Items": {"Audio", "MusicAlbum"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)

			results, err := server.Search(t.Context(), "1", tt.kind, 2)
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

			assert.Equal(t, requests, count.total(), "one request for each kind asked")
		})
	}
}
