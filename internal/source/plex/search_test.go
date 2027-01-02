// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestServerSearch covers the hubs search:
//   - One hubs search of each music library, after the one call that lists the libraries.
//   - The artists, albums, and tracks found, each with the source key, in the libraries' order.
//   - The tracks it returns without files getting them in one batch call, along with the streams
//     that give their bit depth, sample rate, and gain data.
//   - The limit.
//   - Queries that send nothing.
func TestServerSearch(t *testing.T) {
	t.Parallel()

	// tests lists each search and the requests it should send.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// batch is the path of the call that fetches the tracks' files, or "" for none.
		batch string
		// want are the matches.
		want catalog.Results
		// limit is the most matches of each kind.
		limit int
		// searches is how many hubs searches should be sent.
		searches int
	}{
		{
			name: "every kind", query: "3-0", limit: 5, searches: 2, batch: "/library/metadata/330,331",
			want: catalog.Results{
				Artists: []catalog.Artist{{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0}},
				Albums: []catalog.Album{{
					Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", ArtistRef: "310", Genre: "Trip Hop",
					Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []catalog.Track{
					{
						Source: plexKey, Ref: "330", Title: "Track 3-0-1",
						Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
						Year: 1998, Disc: 1,
						Number: 1, Duration: time.Minute,
					},
					{
						Source: plexKey, Ref: "331", Title: "Track 3-0-2",
						Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed,
						Gain: plexAnalyzedSecond,
						Year: 1998, Disc: 1,
						Number: 2, Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "limit", query: "track", limit: 1, searches: 2, batch: "/library/metadata/330",
			want: catalog.Results{
				Artists: []catalog.Artist{}, Albums: []catalog.Album{},
				Tracks: []catalog.Track{{
					Source: plexKey, Ref: "330", Title: "Track 3-0-1",
					Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
					Year: 1998, Disc: 1,
					Number: 1, Duration: time.Minute,
				}},
			},
		},
		{
			name: "no tracks", query: "artist", limit: 5, searches: 2,
			want: catalog.Results{
				Artists: []catalog.Artist{
					{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0},
					{Source: plexKey, Ref: "311", Name: "Artist 3-1", Albums: 0},
					{Source: plexKey, Ref: "410", Name: "Artist 4-0", Albums: 0},
				},
				Albums: []catalog.Album{}, Tracks: []catalog.Track{},
			},
		},
		{
			name: "no match", query: "zebra", limit: 5, searches: 2,
			want: catalog.Results{Artists: []catalog.Artist{}, Albums: []catalog.Album{}, Tracks: []catalog.Track{}},
		},
		{name: "blank query", query: "  ", limit: 5, want: catalog.Results{}},
		{name: "no limit", query: "3-0", limit: 0, want: catalog.Results{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			results, err := server.Search(t.Context(), tt.query, catalog.KindAll, tt.limit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, results)
			assert.Equal(t, tt.searches, count.calls("/hubs/search"))

			for i, sent := range count.sent("/hubs/search") {
				assert.Contains(t, sent, "sectionId="+[]string{"3", "4"}[i], "each search names its library")
			}

			lookups := 0
			if tt.batch != "" {
				lookups = 1
				assert.Equal(t, 1, count.calls(tt.batch), "one call fetches every missing file")
			}

			// The trade for a transient token and the list of libraries are the only other requests.
			assert.Equal(t, tt.searches+lookups+2*min(tt.searches, 1), count.total())
		})
	}
}

// TestServerSearchKind covers a search of one kind.
//
// It asks the server only what that kind needs. A search of artists or of albums sends the hubs
// searches alone, and a search of tracks or of every kind also the call that fetches the tracks'
// files. A search of playlists sends nothing, since gofi shows no Plex playlists among the matches.
func TestServerSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind and the requests a search of it should send.
	tests := []struct {
		// name names the case.
		name string
		// kind is the kind searched for.
		kind catalog.Kind
		// searches is how many hubs searches should be sent.
		searches int
		// lookups is how many calls should fetch the tracks' files.
		lookups int
		// artists is how many artists the search should find.
		artists int
		// albums is how many albums the search should find.
		albums int
		// tracks is how many tracks the search should find.
		tracks int
	}{
		{name: "every kind", kind: catalog.KindAll, searches: 2, lookups: 1, artists: 1, albums: 1, tracks: 2},
		{name: "artists", kind: catalog.KindArtists, searches: 2, lookups: 0, artists: 1, albums: 1, tracks: 0},
		{name: "albums", kind: catalog.KindAlbums, searches: 2, lookups: 0, artists: 1, albums: 1, tracks: 0},
		{name: "tracks", kind: catalog.KindTracks, searches: 2, lookups: 1, artists: 1, albums: 1, tracks: 2},
		{name: "playlists", kind: catalog.KindPlaylists, searches: 0, lookups: 0, artists: 0, albums: 0, tracks: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			results, err := server.Search(t.Context(), "3-0", tt.kind, 5)
			require.NoError(t, err)
			assert.Len(t, results.Artists, tt.artists)
			assert.Len(t, results.Albums, tt.albums)
			assert.Len(t, results.Tracks, tt.tracks)
			assert.Equal(t, tt.searches, count.calls("/hubs/search"))
			assert.Equal(t, tt.lookups, count.calls("/library/metadata/330,331"))

			// The trade for a transient token is the only other request.
			assert.Equal(t, tt.searches+tt.lookups+2*min(tt.searches, 1), count.total())
		})
	}
}
