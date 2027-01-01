// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestServerAlbumTracks covers an album's songs becoming tracks keyed by song ID. The tracks have
// the source key, their album's ID, their disc and track numbers, and their genre, format, and
// replay gain. It also covers an album the server does not have.
func TestServerAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true})

	tracks, err := server.AlbumTracks(t.Context(), "al1")
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{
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
	require.ErrorIs(t, err, api.ErrNotFound)
}

// TestServerSearch covers one search3 call requesting the limit of each kind, whose matches have
// the source key. Blank queries and empty limits send nothing.
func TestServerSearch(t *testing.T) {
	t.Parallel()

	// tests lists each search and how many search3 calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// want are the matches.
		want catalog.Results
		// limit is the most matches of each kind.
		limit int
		// calls is how many search3 calls the search should cost.
		calls int
	}{
		{
			name: "every kind", query: "1", limit: 2, calls: 1,
			want: catalog.Results{
				Artists: []catalog.Artist{{Source: serverKey, Ref: "ar1", Name: "Artist 1", Albums: 2}},
				Albums: []catalog.Album{{
					Source: serverKey, Ref: "al1", Title: "Album 1", Artist: "Artist 0", ArtistRef: "ar0", Genre: "Trip Hop",
					Added: fakeAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []catalog.Track{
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
			want: catalog.Results{Artists: []catalog.Artist{}, Albums: []catalog.Album{}, Tracks: []catalog.Track{}},
		},
		{
			name: "blank query", query: "  ", limit: 5, calls: 0,
			want: catalog.Results{Artists: []catalog.Artist{}, Albums: []catalog.Album{}, Tracks: []catalog.Track{}},
		},
		{
			name: "no limit", query: "1", limit: 0, calls: 0,
			want: catalog.Results{Artists: []catalog.Artist{}, Albums: []catalog.Album{}, Tracks: []catalog.Track{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true})

			results, err := server.Search(t.Context(), tt.query, catalog.KindAll, tt.limit)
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

// TestServerSearchKind covers a search of one kind, which requests up to the limit of that kind and
// none of the others in one search3 call. A search of every kind requests the limit of each.
func TestServerSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind with the artistCount, albumCount, and songCount that search3 is sent.
	// It also lists how many artists, albums, and tracks the search finds.
	tests := []struct {
		name   string
		kind   catalog.Kind
		counts []string
		found  []int
	}{
		{name: "artists", kind: catalog.KindArtists, counts: []string{"2", "0", "0"}, found: []int{1, 0, 0}},
		{name: "albums", kind: catalog.KindAlbums, counts: []string{"0", "2", "0"}, found: []int{0, 1, 0}},
		{name: "tracks", kind: catalog.KindTracks, counts: []string{"0", "0", "2"}, found: []int{0, 0, 2}},
		{name: "every kind", kind: catalog.KindAll, counts: []string{"2", "2", "2"}, found: []int{1, 1, 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true})

			results, err := server.Search(t.Context(), "1", tt.kind, 2)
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

	fake := httptest.NewServer(http.HandlerFunc(subsonictest.Catalog{Albums: 1, Total: true}.Serve))
	t.Cleanup(fake.Close)

	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New("wrong")}, fake.Client())
	require.NoError(t, err)
	assert.Equal(t, "subsonic:3", server.key, "a server that has not said what it runs is keyed by its kind")

	_, err = server.Search(t.Context(), "album", catalog.KindAll, 5)
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "search3: server error 40: Wrong username or password")

	_, err = server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "getAlbumList2: server error 40: Wrong username or password")
}

// TestServerAlbumSortTitle covers an album keeping the title an OpenSubsonic server sorts it
// under.
func TestServerAlbumSortTitle(t *testing.T) {
	t.Parallel()

	server := &server{client: nil, key: serverKey}

	album := server.album(&api.Album{ID: "al1", Name: "The Wall", SortName: "Wall"})
	assert.Equal(t, "Wall", album.SortTitle)
}

// TestServerServerTrack covers a song keeping its album's ID as its album ref and its album
// artist's ID as its artist ref.
//
// Its replay gain becomes gain data, where the values the server leaves out and a peak of 0 count
// as missing. A song without an ID is left out, since it cannot be opened.
func TestServerServerTrack(t *testing.T) {
	t.Parallel()

	server := &server{client: nil, key: serverKey}

	track, ok := server.track(&api.Song{
		ID: "s1", Title: "Teardrop", AlbumID: "al7", ArtistID: "ar1", AlbumArtists: []api.Artist{{ID: "ar6"}},
		ReplayGain: api.ReplayGain{TrackGain: new(-3.5), AlbumGain: nil, TrackPeak: new(0.0), AlbumPeak: new(0.9)},
	})
	assert.True(t, ok)
	assert.Equal(t, "s1", track.Ref)
	assert.Equal(t, "al7", track.AlbumRef)
	assert.Equal(t, "ar6", track.ArtistRef)
	assert.Equal(t, audio.Gain{TrackGain: -3.5, AlbumPeak: 0.9, TrackGainKnown: true, AlbumPeakKnown: true}, track.Gain)
	assert.Equal(t, track.Gain, queue.ItemOf(track).Gain, "the queue item carries the gain data")

	_, ok = server.track(&api.Song{ID: "", Title: "Teardrop"})
	assert.False(t, ok)
}

// TestSourceOpen covers each media type opening a read-ahead stream named for its codec. It
// also covers an unknown type being refused and a server error passing through.
func TestSourceOpen(t *testing.T) {
	t.Parallel()

	types := map[string]string{
		"flac": "audio/flac", "mp3": "audio/mpeg; charset=binary", "ogg": "application/ogg",
		"wav": "audio/x-wav", "aac": "audio/midi", "bad": "%%%",
	}

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "missing" {
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"gone"}}}`)

			return
		}

		w.Header().Set("Content-Type", types[id])
		_, _ = w.Write([]byte("audio:" + id))
	})
	source := sourceOf(t, server)

	for id, codec := range map[string]audio.Codec{
		"flac": audio.CodecFLAC, "mp3": audio.CodecMP3, "ogg": audio.CodecOgg, "wav": audio.CodecWAV,
	} {
		stream, err := source.Open(t.Context(), id)
		require.NoError(t, err, id)

		body, err := io.ReadAll(stream.Body)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, "audio:"+id, string(body))
		assert.Equal(t, codec, stream.Codec)
	}

	_, err := source.Open(t.Context(), "aac")
	require.ErrorIs(t, err, errUnknownFormat)

	_, err = source.Open(t.Context(), "bad")
	require.ErrorIs(t, err, errUnknownFormat)

	_, err = source.Open(t.Context(), "missing")
	require.ErrorIs(t, err, api.ErrNotFound)
}

// TestServerJoined covers the time of a connection to an edited source's server. A source that was never edited
// has none.
func TestServerJoined(t *testing.T) {
	t.Parallel()

	before := time.Now()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: "http://attic.example", ID: 3}
	key := map[string]secrets.Secret{"apikey": secrets.New("key")}

	kept, err := newServer(&acct, key, httpx.NewClient())
	require.NoError(t, err)
	assert.True(t, kept.joined.IsZero())

	acct.Revision = 1

	edited, err := newServer(&acct, key, httpx.NewClient())
	require.NoError(t, err)
	assert.False(t, edited.joined.Before(before))
}
