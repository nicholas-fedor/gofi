// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// TestOpen covers a server built from an API key, which sends no request until asked, then
// checked, and the refusals: a key the server refuses on its first call, missing credentials
// and a bad URL.
func TestOpen(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(fakeCatalog{albums: 1, total: true}.serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}

	server, err := Open(&acct, map[string]secrets.Secret{"apikey": secrets.New(testKey)}, nil, client)
	require.NoError(t, err)
	assert.Zero(t, count.total(), "opening sends no request")

	software, err := server.Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "navidrome", software)

	refused, err := Open(&acct, map[string]secrets.Secret{"apikey": secrets.New("wrong")}, nil, client)
	require.NoError(t, err)

	_, err = refused.Describe(t.Context())
	require.ErrorIs(t, err, ErrBadCredentials)

	_, err = Open(&acct, map[string]secrets.Secret{}, nil, client)
	require.ErrorIs(t, err, ErrNoCredentials)

	bad := acct
	bad.URL = "music.example"

	_, err = Open(&bad, map[string]secrets.Secret{"apikey": secrets.New(testKey)}, nil, client)
	require.ErrorIs(t, err, ErrBadURL)
}

// TestServerAlbumTracks covers an album's songs becoming tracks keyed by song ID and carrying
// the source key, their album's ID, their disc and track numbers, genre, format and replay gain,
// and an album the server does not have.
func TestServerAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := connected(t, fakeCatalog{albums: 3, total: true})

	tracks, err := server.AlbumTracks(t.Context(), "al1")
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{
		{
			Source: serverKey, Ref: "s1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "al1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 1, Duration: time.Minute,
		},
		{
			Source: serverKey, Ref: "s1-2", Title: "Song 1-2", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "al1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)
	assert.Equal(t, 1, count.calls("/rest/getAlbum"))

	_, err = server.AlbumTracks(t.Context(), "al9")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestServerSearch covers one search3 call asking for limit of each kind, the matches carrying
// the source key, and blank queries and empty limits sending nothing.
func TestServerSearch(t *testing.T) {
	t.Parallel()

	// tests lists each search and how many search3 calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// want are the matches.
		want sources.Results
		// limit is the most matches of each kind.
		limit int
		// calls is how many search3 calls the search should cost.
		calls int
	}{
		{
			name: "every kind", query: "1", limit: 2, calls: 1,
			want: sources.Results{
				Artists: []sources.Artist{{Source: serverKey, Ref: "ar1", Name: "Artist 1", Albums: 2}},
				Albums: []sources.Album{{
					Source: serverKey, Ref: "al1", Title: "Album 1", Artist: "Artist 0", Genre: "Trip Hop",
					Added: fakeAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []sources.Track{
					{
						Source: serverKey, Ref: "s0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0",
						AlbumRef: "al0", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 1,
						Duration: time.Minute,
					},
					{
						Source: serverKey, Ref: "s1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
						AlbumRef: "al1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 1,
						Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "no match", query: "zebra", limit: 5, calls: 1,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
		{
			name: "blank query", query: "  ", limit: 5, calls: 0,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
		{
			name: "no limit", query: "1", limit: 0, calls: 0,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, fakeCatalog{albums: 3, total: true})

			results, err := server.Search(t.Context(), tt.query, tt.limit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, results)
			assert.Equal(t, tt.calls, count.calls("/rest/search3"))

			limit := strconv.Itoa(tt.limit)

			for _, sent := range count.sent("/rest/search3") {
				params, parseErr := url.ParseQuery(sent)
				require.NoError(t, parseErr)
				assert.Equal(t, []string{limit, limit, limit},
					[]string{params.Get("artistCount"), params.Get("albumCount"), params.Get("songCount")})
			}
		})
	}
}

// TestServerSearchKind covers a search of one kind asking search3 in one call for up to the
// limit of that kind and none of the others, and every kind asking for the limit of each.
func TestServerSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind with the counts search3 is sent, as artistCount, albumCount and
	// songCount, and how many artists, albums and tracks the search finds.
	tests := []struct {
		name   string
		kind   search.Kind
		counts []string
		found  []int
	}{
		{name: "artists", kind: search.KindArtists, counts: []string{"2", "0", "0"}, found: []int{1, 0, 0}},
		{name: "albums", kind: search.KindAlbums, counts: []string{"0", "2", "0"}, found: []int{0, 1, 0}},
		{name: "tracks", kind: search.KindTracks, counts: []string{"0", "0", "2"}, found: []int{0, 0, 2}},
		{name: "every kind", kind: search.KindAll, counts: []string{"2", "2", "2"}, found: []int{1, 1, 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, fakeCatalog{albums: 3, total: true})

			results, err := server.SearchKind(t.Context(), "1", tt.kind, 2)
			require.NoError(t, err)
			found := []int{len(results.Artists), len(results.Albums), len(results.Tracks)}
			assert.Equal(t, tt.found, found)

			sent := count.sent("/rest/search3")
			require.Len(t, sent, 1, "one call asks for the kind")

			params, err := url.ParseQuery(sent[0])
			require.NoError(t, err)
			counts := []string{params.Get("artistCount"), params.Get("albumCount"), params.Get("songCount")}
			assert.Equal(t, tt.counts, counts)
		})
	}
}

// TestServerSearchFailure covers a server that refuses the credentials failing the search.
func TestServerSearchFailure(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(fakeCatalog{albums: 1, total: true}.serve))
	t.Cleanup(fake.Close)

	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New("wrong")}, fake.Client())
	require.NoError(t, err)
	assert.Equal(t, "subsonic:3", server.key, "a server that has not said what it runs is keyed by its kind")

	_, err = server.Search(t.Context(), "album", 5)
	require.ErrorIs(t, err, ErrBadCredentials)

	_, err = server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.ErrorIs(t, err, ErrBadCredentials)
}

// TestServerServerTrack covers a song keeping its album's ID as its album ref, its replay gain
// becoming gain data with the values the server leaves out, and a peak of 0, missing, and a
// song without an ID being left out, since it cannot be opened.
func TestServerServerTrack(t *testing.T) {
	t.Parallel()

	server := &server{client: nil, key: serverKey}

	track, ok := server.track(&Song{
		ID: "s1", Title: "Teardrop", AlbumID: "al7",
		ReplayGain: ReplayGain{TrackGain: new(-3.5), AlbumGain: nil, TrackPeak: new(0.0), AlbumPeak: new(0.9)},
	})
	assert.True(t, ok)
	assert.Equal(t, "s1", track.Ref)
	assert.Equal(t, "al7", track.AlbumRef)
	assert.Equal(t, playback.Gain{TrackGain: -3.5, AlbumPeak: 0.9, TrackGainKnown: true, AlbumPeakKnown: true}, track.Gain)
	assert.Equal(t, track.Gain, track.Item().Gain, "the queue item carries the gain data")

	_, ok = server.track(&Song{ID: "", Title: "Teardrop"})
	assert.False(t, ok)
}
