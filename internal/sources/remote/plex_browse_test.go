// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// TestPlexAlbums covers the walk across two music libraries: pages that start in either, cross
// from one to the next or run past the end, each library asked once per page with its place in
// the page carried over from the counts before it, the total summed, an artist's albums cut
// from one call, and the refusals.
func TestPlexAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked for and the listings it should cost in each library.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// first is the start and size of each listing of the first library.
		first [][2]string
		// second is the start and size of each listing of the second library.
		second [][2]string
		// query is the page asked for.
		query sources.AlbumQuery
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "first page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2},
			want: []string{"320", "321"}, total: 5,
			first: [][2]string{{"0", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page across the libraries", query: sources.AlbumQuery{Artist: "", Offset: 2, Limit: 2},
			want: []string{"322", "420"}, total: 5,
			first: [][2]string{{"2", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page in the second library", query: sources.AlbumQuery{Artist: "", Offset: 3, Limit: 5},
			want: []string{"420", "421"}, total: 5,
			first: [][2]string{{"3", "5"}}, second: [][2]string{{"0", "5"}},
		},
		{
			name: "every album", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10},
			want: []string{"320", "321", "322", "420", "421"}, total: 5,
			first: [][2]string{{"0", "10"}}, second: [][2]string{{"0", "7"}},
		},
		{
			name: "past the end", query: sources.AlbumQuery{Artist: "", Offset: 50, Limit: 2},
			want: []string{}, total: 5,
			first: [][2]string{{"50", "2"}}, second: [][2]string{{"47", "2"}},
		},
		{
			name: "artist's albums", query: sources.AlbumQuery{Artist: "310", Offset: 0, Limit: 10},
			want: []string{"320", "321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "page of an artist's albums", query: sources.AlbumQuery{Artist: "310", Offset: 1, Limit: 1},
			want: []string{"321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "past an artist's albums", query: sources.AlbumQuery{Artist: "311", Offset: 2, Limit: 5},
			want: []string{}, total: 1, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "artist that is not a rating key", query: sources.AlbumQuery{Artist: "abc", Offset: 0, Limit: 5},
			wantErr: plex.ErrBadKey, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "unknown artist", query: sources.AlbumQuery{Artist: "399", Offset: 0, Limit: 5},
			wantErr: plex.ErrNotFound, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "negative offset", query: sources.AlbumQuery{Artist: "", Offset: -1, Limit: 5},
			wantErr: ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "empty page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0},
			wantErr: ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := plexBrowser(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.first, pageAt(t, count, plexFirst))
			assert.Equal(t, tt.second, pageAt(t, count, plexSecond))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			if tt.query.Artist == "" {
				assert.Equal(t, 1, count.calls(plexSections), "each page lists the libraries once")
			}
		})
	}
}

// TestPlexBrowseFailures covers a call failing partway through: a library that cannot be
// listed fails the whole page, a failed lookup of the files fails the search, and the error says
// what was being listed without carrying the server's token.
func TestPlexBrowseFailures(t *testing.T) {
	t.Parallel()

	// tests lists each request the server refuses and the call it fails.
	tests := []struct {
		// name names the case.
		name string
		// refused is the path the server refuses.
		refused string
		// call makes the call that sends the refused request and returns its error.
		call func(context.Context, *plexServer) error
		// want is text the error should hold.
		want string
	}{
		{
			name: "second library", refused: plexSecond, want: "list albums",
			call: func(ctx context.Context, server *plexServer) error {
				_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "libraries", refused: plexSections, want: plexSections,
			call: func(ctx context.Context, server *plexServer) error {
				_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "files of the matching tracks", refused: "/library/metadata/330,331", want: "/library/metadata",
			call: func(ctx context.Context, server *plexServer) error {
				_, err := server.Search(ctx, "3-0", 5)

				return err
			},
		},
		{
			name: "search", refused: "/hubs/search", want: "/hubs/search",
			call: func(ctx context.Context, server *plexServer) error {
				_, err := server.Search(ctx, "3-0", 5)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := plexBrowser(t, [2]int{3, 2})
			count.refuse(tt.refused)

			err := tt.call(t.Context(), server)
			require.ErrorContains(t, err, tt.want)
			assert.NotContains(t, err.Error(), "server-token", "the stored token stays out of errors")
			assert.NotContains(t, err.Error(), "transient-", "a transient token stays out of errors")
			assert.Equal(t, 1, count.calls(tt.refused), "a failure is not retried")
		})
	}
}

// TestPlexAlbumsCarryKey covers an album becoming a listed album with the source key, its
// rating key as its ref, and the details the listing gives, including its first genre and when
// the server added it.
func TestPlexAlbumsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := plexBrowser(t, [2]int{1, 0})

	page, err := server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Album]{
		Items: []sources.Album{{
			Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", Genre: "Trip Hop",
			Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
		}},
		Total: 1,
	}, page)
}

// TestPlexAlbumTracks covers an album's tracks keyed by their part keys and carrying the source
// key, the album's hoisted details, their disc and track numbers and the codec without the
// streams the listing leaves out, the first one playing, and the refs that list nothing or fail.
func TestPlexAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := plexBrowser(t, [2]int{2, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "321")
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{
		{
			Source: plexKey, Ref: "/library/parts/332/1/file.flac", Title: "Track 3-1-1", Artist: "Artist 3-0",
			Album: "Album 3-1", Format: plexListed, Year: 1998, Disc: 1, Number: 1, Duration: time.Minute,
		},
		{
			Source: plexKey, Ref: "/library/parts/333/1/file.flac", Title: "Track 3-1-2", Artist: "Artist 3-0",
			Album: "Album 3-1", Format: plexListed, Year: 1998, Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)
	assert.Equal(t, 1, count.calls("/library/metadata/321/children"))

	item := tracks[0].Item()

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
	require.ErrorIs(t, err, plex.ErrNotFound)

	_, err = server.AlbumTracks(ctx, "../identity")
	require.ErrorIs(t, err, plex.ErrBadKey)
}

// TestPlexServerTrack covers a track without a file, or with a file that has no key, being left
// out, since it cannot be opened.
func TestPlexServerTrack(t *testing.T) {
	t.Parallel()

	server := &plexServer{key: plexKey}

	track, ok := server.track(&plex.Metadata{
		RatingKey: "9", Title: "Exchange", Media: []plex.Media{{Part: []plex.Part{{Key: "/library/parts/9/1/file.flac"}}}},
	})
	assert.True(t, ok)
	assert.Equal(t, "/library/parts/9/1/file.flac", track.Ref)

	_, ok = server.track(&plex.Metadata{RatingKey: "9", Title: "Exchange"})
	assert.False(t, ok, "no file")

	_, ok = server.track(&plex.Metadata{RatingKey: "9", Title: "Exchange", Media: []plex.Media{{Part: []plex.Part{{}}}}})
	assert.False(t, ok, "a file without a key")
}

// TestPlexSearch covers the hubs search finding artists, albums and tracks that carry the source
// key, the tracks it returns without files getting them in one batch call along with the streams
// that give their bit depth and sample rate, the limit, and queries that send nothing.
func TestPlexSearch(t *testing.T) {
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
		want sources.Results
		// limit is the most matches of each kind.
		limit int
		// searches is how many hubs searches should be sent.
		searches int
	}{
		{
			name: "every kind", query: "3-0", limit: 5, searches: 1, batch: "/library/metadata/330,331",
			want: sources.Results{
				Artists: []sources.Artist{{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0}},
				Albums: []sources.Album{{
					Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", Genre: "Trip Hop",
					Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []sources.Track{
					{
						Source: plexKey, Ref: "/library/parts/330/1/file.flac", Title: "Track 3-0-1",
						Artist: "Artist 3-0", Album: "Album 3-0", Format: plexStreamed, Year: 1998, Disc: 1,
						Number: 1, Duration: time.Minute,
					},
					{
						Source: plexKey, Ref: "/library/parts/331/1/file.flac", Title: "Track 3-0-2",
						Artist: "Artist 3-0", Album: "Album 3-0", Format: plexStreamed, Year: 1998, Disc: 1,
						Number: 2, Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "limit", query: "track", limit: 1, searches: 1, batch: "/library/metadata/330",
			want: sources.Results{
				Artists: []sources.Artist{}, Albums: []sources.Album{},
				Tracks: []sources.Track{{
					Source: plexKey, Ref: "/library/parts/330/1/file.flac", Title: "Track 3-0-1",
					Artist: "Artist 3-0", Album: "Album 3-0", Format: plexStreamed, Year: 1998, Disc: 1,
					Number: 1, Duration: time.Minute,
				}},
			},
		},
		{
			name: "no tracks", query: "artist", limit: 5, searches: 1,
			want: sources.Results{
				Artists: []sources.Artist{
					{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0},
					{Source: plexKey, Ref: "311", Name: "Artist 3-1", Albums: 0},
					{Source: plexKey, Ref: "410", Name: "Artist 4-0", Albums: 0},
				},
				Albums: []sources.Album{}, Tracks: []sources.Track{},
			},
		},
		{
			name: "no match", query: "zebra", limit: 5, searches: 1,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
		{name: "blank query", query: "  ", limit: 5, want: sources.Results{}},
		{name: "no limit", query: "3-0", limit: 0, want: sources.Results{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := plexBrowser(t, [2]int{3, 2})

			results, err := server.Search(t.Context(), tt.query, tt.limit)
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

// TestPlexFormat covers a track's codec falling back from its encoding's to its audio stream's
// and then to its container, and a track without a file.
func TestPlexFormat(t *testing.T) {
	t.Parallel()

	stream := plex.Stream{Codec: "alac", StreamType: 2, BitDepth: 24, SamplingRate: 48000}
	track := plex.Metadata{Media: []plex.Media{{Part: []plex.Part{{Key: "/p", Container: "m4a", Stream: []plex.Stream{stream}}}}}}
	assert.Equal(t, playback.Format{Codec: "ALAC", BitDepth: 24, SampleRate: 48000}, plexFormat(&track))

	track.Media[0].Part[0].Stream = nil
	assert.Equal(t, playback.Format{Codec: "M4A", BitDepth: 0, SampleRate: 0}, plexFormat(&track))
	assert.Equal(t, playback.Format{}, plexFormat(&plex.Metadata{}))
}
