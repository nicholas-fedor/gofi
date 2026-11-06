// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSongCodec covers naming a song's format from its suffix, or from its media type when the
// server sends no suffix. It names nothing when the server sends neither.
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

// TestSongLength covers a song's length in seconds, and the lengths that read as unknown: none, a
// negative one, and one too long for a duration, which would otherwise wrap.
func TestSongLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 379*time.Second, (&Song{Duration: 379}).Length())
	assert.Zero(t, (&Song{}).Length())
	assert.Zero(t, (&Song{Duration: -1}).Length())
	assert.Zero(t, (&Song{Duration: math.MaxInt}).Length())
}

// TestSongReplayGain covers decoding an OpenSubsonic song's replay gain. It covers every value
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

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "raw", query.Get("format"))

		switch query.Get("id") {
		case "s1":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC-audio"))
		case "odd":
			writeJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		default:
			writeJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"no song"}}}`)
		}
	})
	client := newClient(t, server, testPassword)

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
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = (&Client{http: client.http, base: client.base, auth: Auth{}}).Stream(t.Context(), "s1")
	require.ErrorIs(t, err, ErrNoCredentials)
}

// TestSoftwareString covers naming servers that report more or less about themselves.
func TestSoftwareString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "navidrome 0.53.3", Software{Type: "navidrome", Version: "0.53.3"}.String())
	assert.Equal(t, "gonic", Software{Type: "gonic"}.String())
	assert.Equal(t, "Subsonic API 1.16.1", Software{API: "1.16.1"}.String())
}
