// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
)

// TestSongCodec covers naming a song's format from its suffix, or from its media type when the
// server sends no suffix. The name is empty when the suffix is empty and the media type is
// malformed or empty too.
func TestSongCodec(t *testing.T) {
	t.Parallel()

	// tests lists each song and the name Codec should give.
	tests := []struct {
		// name names the case.
		name string
		// song is the song.
		song Song
		// want is the name.
		want string
	}{
		{name: "suffix", song: Song{Suffix: "flac", ContentType: "audio/flac"}, want: "FLAC"},
		{name: "media type", song: Song{ContentType: "audio/x-flac; charset=binary"}, want: "FLAC"},
		{name: "mpeg media type", song: Song{ContentType: "audio/mpeg"}, want: "MP3"},
		{name: "malformed media type", song: Song{ContentType: "audio/flac;="}, want: ""},
		{name: "neither", song: Song{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.song.Codec())
		})
	}
}

// TestSongAlbumArtistID covers the album artist a song names: the first album artist an
// OpenSubsonic server sends, or else the song's artist, or none. It also covers a song decoded
// from the server's own field names.
func TestSongAlbumArtistID(t *testing.T) {
	t.Parallel()

	// tests lists each song with the album artist ID it names.
	tests := []struct {
		// name names the case.
		name string
		// song is the song.
		song Song
		// want is the ID.
		want string
	}{
		{name: "album artists", song: Song{AlbumArtists: []Artist{{ID: "ar6"}, {ID: "ar7"}}, ArtistID: "ar1"}, want: "ar6"},
		{name: "album artist without an ID", song: Song{AlbumArtists: []Artist{{Name: "Six"}}, ArtistID: "ar1"}, want: "ar1"},
		{name: "artist alone", song: Song{ArtistID: "ar1"}, want: "ar1"},
		{name: "neither", song: Song{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.song.AlbumArtistID())
		})
	}

	var decoded Song

	require.NoError(t, json.Unmarshal([]byte(`{"artistId":"ar1","albumArtists":[{"id":"ar6","name":"Six"}]}`), &decoded))
	assert.Equal(t, "ar6", decoded.AlbumArtistID(), "the server's field names")
}

// TestSongLength covers a song's length in seconds, and the lengths that read as unknown: none, a
// negative one, and one too long for a duration, which would otherwise wrap.
func TestSongLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 379*time.Second, (&Song{Duration: 379}).Length())
	assert.Zero(t, (&Song{}).Length())
	assert.Zero(t, (&Song{Duration: -1}).Length())
	assert.Zero(t, (&Song{Duration: math.MaxInt}).Length())
}

// TestSongLastPlayed covers the date an OpenSubsonic server says a song was last played, and the
// dates that read as unknown: none, as a plain Subsonic server sends, and one that is not RFC 3339.
func TestSongLastPlayed(t *testing.T) {
	t.Parallel()

	// tests lists the dates a server sends and what LastPlayed makes of each.
	tests := []struct {
		// want is the time LastPlayed returns.
		want time.Time
		// name names the case.
		name string
		// played is the date the server sent.
		played string
	}{
		{name: "date", played: "2023-03-26T22:27:46Z", want: time.Date(2023, time.March, 26, 22, 27, 46, 0, time.UTC)},
		{name: "none", played: "", want: time.Time{}},
		{name: "not RFC 3339", played: "26 March 2023", want: time.Time{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.True(t, tt.want.Equal((&Song{Played: tt.played}).LastPlayed()))
		})
	}
}

// TestSongReplayGain covers decoding an OpenSubsonic song's replay gain. It covers each value
// the server sends and the values it leaves out. The base and fallback gains are not read. It
// also covers a song from a server without the extension.
func TestSongReplayGain(t *testing.T) {
	t.Parallel()

	// tests lists each song as the server sends it and the replay gain it decodes to.
	tests := []struct {
		// name names the case.
		name string
		// body is the song's JSON.
		body string
		// want is the replay gain.
		want ReplayGain
	}{
		{
			name: "full",
			body: `{"id": "s1", "replayGain": {"trackGain": -7.1, "albumGain": -6.5, "trackPeak": 0.98,
				"albumPeak": 1, "baseGain": 2, "fallbackGain": -8}}`,
			want: ReplayGain{TrackGain: new(-7.1), AlbumGain: new(-6.5), TrackPeak: new(0.98), AlbumPeak: new(1.0)},
		},
		{
			name: "partial",
			body: `{"id": "s1", "replayGain": {"trackGain": 0}}`,
			want: ReplayGain{TrackGain: new(0.0)},
		},
		{name: "absent", body: `{"id": "s1"}`, want: ReplayGain{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var song Song
			require.NoError(t, json.Unmarshal([]byte(tt.body), &song))
			assert.Equal(t, tt.want, song.ReplayGain)
		})
	}
}

// TestStream covers a song streaming its original file, and the server answering with an error
// or an unexpected JSON body instead of audio.
func TestStream(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "raw", query.Get("format"))

		switch query.Get("id") {
		case "s1":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC-audio"))
		case "odd":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		default:
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"no song"}}}`)
		}
	})
	client := newClient(t, server, subsonictest.ServerPassword)

	stream, err := client.Stream(t.Context(), "s1")
	require.NoError(t, err)

	audio, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC-audio", string(audio))
	assert.Equal(t, "audio/flac", stream.ContentType)

	_, err = client.Stream(t.Context(), "missing")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.Stream(t.Context(), "odd")
	require.ErrorIs(t, err, errBadResponse)

	_, err = (&Client{http: client.http, base: client.base, auth: Auth{}}).Stream(t.Context(), "s1")
	require.ErrorIs(t, err, errNoCredentials)
}

// TestSoftwareString covers naming servers that report more or less about themselves.
func TestSoftwareString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "navidrome 0.53.3", Software{Type: "navidrome", Version: "0.53.3"}.String())
	assert.Equal(t, "gonic", Software{Type: "gonic"}.String())
	assert.Equal(t, "Subsonic API 1.16.1", Software{API: "1.16.1"}.String())
}

// scrobbles returns a fake server that records the query of every scrobble call, and answers
// a song it does not have with error 70.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: a client of the server.
//   - func() []url.Values: the recorded queries, in order.
func scrobbles(t *testing.T) (*Client, func() []url.Values) {
	t.Helper()

	var (
		mu   sync.Mutex
		seen []url.Values
	)

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/scrobble" {
			http.NotFound(w, r)

			return
		}

		query := r.URL.Query()

		mu.Lock()
		seen = append(seen, url.Values{
			"id": query["id"], "time": query["time"], "submission": query["submission"],
		})
		mu.Unlock()

		if query.Get("id") != "song-1" {
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","version":"1.16.1",
				"error":{"code":70,"message":"Song not found"}}}`)

			return
		}

		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	})

	return newClient(t, server, subsonictest.ServerPassword), func() []url.Values {
		mu.Lock()
		defer mu.Unlock()

		return append([]url.Values(nil), seen...)
	}
}

// TestNowPlaying covers the now-playing report, a scrobble call that is not a submission and
// has no time. It also covers the server's not found for a song it does not have.
func TestNowPlaying(t *testing.T) {
	t.Parallel()

	client, seen := scrobbles(t)

	require.NoError(t, client.NowPlaying(t.Context(), "song-1"))
	require.ErrorIs(t, client.NowPlaying(t.Context(), "song-2"), ErrNotFound)

	assert.Equal(t, []url.Values{
		{"id": {"song-1"}, "time": nil, "submission": {"false"}},
		{"id": {"song-2"}, "time": nil, "submission": {"false"}},
	}, seen())
}

// TestScrobble covers the play report, a submission with the time the play started in
// milliseconds. It also covers the server's not found for a song it does not have.
func TestScrobble(t *testing.T) {
	t.Parallel()

	client, seen := scrobbles(t)
	at := time.UnixMilli(1_700_000_000_123)

	require.NoError(t, client.Scrobble(t.Context(), "song-1", at))
	require.ErrorIs(t, client.Scrobble(t.Context(), "song-2", at), ErrNotFound)

	assert.Equal(t, []url.Values{
		{"id": {"song-1"}, "time": {"1700000000123"}, "submission": {"true"}},
		{"id": {"song-2"}, "time": {"1700000000123"}, "submission": {"true"}},
	}, seen())
}
