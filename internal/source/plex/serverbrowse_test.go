// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerBrowseFailures covers a call failing partway through. A library that cannot be
// listed fails the whole page. A failed lookup of the files fails the search. A failed lookup
// of the streams fails the album's tracks. The error says what was being listed without
// carrying the server's token.
func TestServerBrowseFailures(t *testing.T) {
	t.Parallel()

	// tests lists each request the server refuses and the call it fails.
	tests := []struct {
		// name names the case.
		name string
		// refused is the path the server refuses.
		refused string
		// call makes the call that sends the refused request and returns its error.
		call func(context.Context, *server) error
		// want is text the error should hold.
		want string
	}{
		{
			name: "second library", refused: plexSecond, want: "list albums",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "libraries", refused: plexSections, want: plexSections,
			call: func(ctx context.Context, server *server) error {
				_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "files of the matching tracks", refused: "/library/metadata/330,331", want: "/library/metadata",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Search(ctx, "3-0", catalog.KindAll, 5)

				return err
			},
		},
		{
			name: "streams of the album's tracks", refused: "/library/metadata/332,333", want: "/library/metadata",
			call: func(ctx context.Context, server *server) error {
				_, err := server.AlbumTracks(ctx, "321")

				return err
			},
		},
		{
			name: "search", refused: "/hubs/search", want: "/hubs/search",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Search(ctx, "3-0", catalog.KindAll, 5)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})
			count.refuse(tt.refused)

			err := tt.call(t.Context(), server)
			require.ErrorContains(t, err, tt.want)
			assert.NotContains(t, err.Error(), "server-token", "the stored token stays out of errors")
			assert.NotContains(t, err.Error(), "transient-", "a transient token stays out of errors")
			assert.Equal(t, 1, count.calls(tt.refused), "a failure is not retried")
		})
	}
}

// TestServerAlbumTracks covers an album's tracks. Each is keyed by its part key and carries:
//   - The source key.
//   - The album's hoisted details and rating key.
//   - Its disc and track numbers.
//   - The bit depth, sample rate and gain data of its own streams, which one lookup of every
//     track fills in since the listing leaves them out.
//
// It also covers the first one playing, and the refs that list nothing or fail.
func TestServerAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "321")
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{
		{
			Source: plexKey, Ref: "332", Title: "Track 3-1-1", Artist: "Artist 3-0",
			Album: "Album 3-1", AlbumRef: "321", Format: plexStreamed, Gain: plexAnalyzed, Year: 1998, Disc: 1,
			Number: 1, Duration: time.Minute,
		},
		{
			Source: plexKey, Ref: "333", Title: "Track 3-1-2", Artist: "Artist 3-0",
			Album: "Album 3-1", AlbumRef: "321", Format: plexStreamed, Gain: plexAnalyzedSecond, Year: 1998,
			Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)
	assert.Equal(t, 1, count.calls("/library/metadata/321/children"))
	assert.Equal(t, 1, count.calls("/library/metadata/332,333"), "one lookup fills in every track's streams")

	item := queue.ItemOf(tracks[0])

	stream, err := server.Source().Open(ctx, item.Ref)
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))

	tracks, err = server.AlbumTracks(ctx, "330")
	require.NoError(t, err)
	assert.Empty(t, tracks, "a track has no tracks of its own")

	_, err = server.AlbumTracks(ctx, "399")
	require.ErrorIs(t, err, pms.ErrNotFound)

	_, err = server.AlbumTracks(ctx, "../identity")
	require.ErrorIs(t, err, pms.ErrBadKey)
}

// TestServerServerTrack covers a track without a file, or with a file that has no key, being left
// out, since it cannot be opened.
func TestServerServerTrack(t *testing.T) {
	t.Parallel()

	server := &server{key: plexKey}

	track, ok := server.track(&pms.Metadata{
		RatingKey: "9", Title: "Exchange", Media: []pms.Media{{Part: []pms.Part{{Key: "/library/parts/9/1/file.flac"}}}},
	})
	assert.True(t, ok)
	assert.Equal(t, "9", track.Ref)

	_, ok = server.track(&pms.Metadata{RatingKey: "9", Title: "Exchange"})
	assert.False(t, ok, "no file")

	_, ok = server.track(&pms.Metadata{RatingKey: "9", Title: "Exchange", Media: []pms.Media{{Part: []pms.Part{{}}}}})
	assert.False(t, ok, "a file without a key")
}

// TestServerSearch covers the hubs search:
//   - Artists, albums and tracks found that carry the source key.
//   - The tracks it returns without files getting them in one batch call, along with the
//     streams that give their bit depth, sample rate and gain data.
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
			name: "every kind", query: "3-0", limit: 5, searches: 1, batch: "/library/metadata/330,331",
			want: catalog.Results{
				Artists: []catalog.Artist{{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0}},
				Albums: []catalog.Album{{
					Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", Genre: "Trip Hop",
					Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []catalog.Track{
					{
						Source: plexKey, Ref: "330", Title: "Track 3-0-1",
						Artist: "Artist 3-0", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
						Year: 1998, Disc: 1,
						Number: 1, Duration: time.Minute,
					},
					{
						Source: plexKey, Ref: "331", Title: "Track 3-0-2",
						Artist: "Artist 3-0", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed,
						Gain: plexAnalyzedSecond,
						Year: 1998, Disc: 1,
						Number: 2, Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "limit", query: "track", limit: 1, searches: 1, batch: "/library/metadata/330",
			want: catalog.Results{
				Artists: []catalog.Artist{}, Albums: []catalog.Album{},
				Tracks: []catalog.Track{{
					Source: plexKey, Ref: "330", Title: "Track 3-0-1",
					Artist: "Artist 3-0", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
					Year: 1998, Disc: 1,
					Number: 1, Duration: time.Minute,
				}},
			},
		},
		{
			name: "no tracks", query: "artist", limit: 5, searches: 1,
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
			name: "no match", query: "zebra", limit: 5, searches: 1,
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

			lookups := 0
			if tt.batch != "" {
				lookups = 1
				assert.Equal(t, 1, count.calls(tt.batch), "one call fetches every missing file")
			}

			// The trade for a transient token is the only other request.
			assert.Equal(t, tt.searches+lookups+min(tt.searches, 1), count.total())
		})
	}
}

// TestServerFormat covers:
//   - A track's codec falling back from its encoding's to its audio stream's and then to its
//     container.
//   - Its bitrate falling back from its encoding's to its audio stream's.
//   - A track without a file.
func TestServerFormat(t *testing.T) {
	t.Parallel()

	stream := pms.Stream{Codec: "alac", StreamType: 2, BitDepth: 24, SamplingRate: 48000, Bitrate: 2116}
	track := pms.Metadata{Media: []pms.Media{{Part: []pms.Part{{Key: "/p", Container: "m4a", Stream: []pms.Stream{stream}}}}}}
	assert.Equal(t, audio.Format{Codec: "ALAC", BitDepth: 24, SampleRate: 48000, Bitrate: 2116}, plexFormat(&track))

	track.Media[0].Bitrate = 2120
	assert.Equal(t, 2120, plexFormat(&track).Bitrate, "the encoding's bitrate comes first")

	track.Media[0].Bitrate = -5
	track.Media[0].Part[0].Stream = nil
	assert.Equal(t, audio.Format{Codec: "M4A", BitDepth: 0, SampleRate: 0, Bitrate: 0}, plexFormat(&track))
	assert.Equal(t, audio.Format{}, plexFormat(&pms.Metadata{}))
}
