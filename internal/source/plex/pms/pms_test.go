// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// newTestServer returns a server client against the fake.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - token: the server token.
//
// Returns:
//   - *MediaServer: the client.
func newTestServer(t *testing.T, fake *fakePlex, token string) *MediaServer {
	t.Helper()

	server, err := NewMediaServer(httpx.NewClient(), fake.server.URL+"/", testClient, secrets.New(token))
	require.NoError(t, err)

	return server
}

// TestServer covers the server's identity, its music sections, and a stream, with the server token
// in the header.
func TestServer(t *testing.T) {
	t.Parallel()

	fake := newFakePlex(t)
	server := newTestServer(t, fake, testServerToken)
	ctx := t.Context()

	machine, serverVersion, err := server.Identity(ctx)
	require.NoError(t, err)
	assert.Equal(t, testMachine, machine)
	assert.Equal(t, "1.41", serverVersion)

	sections, err := server.MusicSections(ctx)
	require.NoError(t, err)
	require.Len(t, sections, 1)
	assert.Equal(t, Section{Key: "3", Title: "Music", Type: musicSection}, sections[0])

	body, err := server.Stream(ctx, "/library/parts/7/1700000000/file.flac")
	require.NoError(t, err)

	audio, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, "fLaC", string(audio))
}

// TestServerErrors covers an expired token, a missing item, a bad address, and a dead server.
func TestServerErrors(t *testing.T) {
	t.Parallel()

	fake := newFakePlex(t)
	ctx := t.Context()

	_, _, err := newTestServer(t, fake, "old").Identity(ctx)
	require.ErrorIs(t, err, ErrExpired)

	_, err = newTestServer(t, fake, testServerToken).Stream(ctx, "/library/parts/1/1/missing.flac")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = NewMediaServer(httpx.NewClient(), "ftp://den", testClient, secrets.Secret{})
	require.ErrorIs(t, err, ErrBadResponse)

	server := newTestServer(t, fake, testServerToken)

	fake.server.Close()

	_, err = server.MusicSections(ctx)
	require.Error(t, err)
}

// TestTrackDecode covers tracks as Plex lists them:
//   - A numeric ID decoding as text.
//   - The album artist or the track's own artist.
//   - The album's year filling in for a track without one.
//   - A track with a file, its codec, bitrates, streams, and genres.
//   - A track without any of them.
func TestTrackDecode(t *testing.T) {
	t.Parallel()

	var tracks []Metadata

	require.NoError(t, json.Unmarshal([]byte(`[
		{"ratingKey":7,"title":"Angel","grandparentTitle":"Massive Attack","parentTitle":"Mezzanine",
		 "index":1,"parentIndex":1,"year":1998,"duration":379000,"addedAt":1700000000,
		 "Genre":[{"tag":"Trip Hop"},{"tag":"Electronic"}],
		 "Media":[{"audioCodec":"flac","bitrate":2304,"Part":[{"key":"/library/parts/7/1700000000/file.flac",
		  "container":"flac","size":42,"Stream":[{"streamType":4,"codec":"lrc"},
		  {"streamType":2,"codec":"flac","bitDepth":24,"samplingRate":96000,"bitrate":2298}]}]}]},
		{"ratingKey":"8","title":"Teardrop","grandparentTitle":"Massive Attack",
		 "originalTitle":"Massive Attack feat. Elizabeth Fraser","parentTitle":"Mezzanine","duration":329000,
		 "parentYear":1998,"Media":[]}]`), &tracks))
	require.Len(t, tracks, 2)

	angel := tracks[0]
	assert.Equal(t, flexString("7"), angel.RatingKey, "a numeric ID decodes as text")
	assert.Equal(t, "Massive Attack", angel.Artist())
	assert.Equal(t, 1998, angel.ReleaseYear())
	assert.Equal(t, 379*time.Second, angel.Length())
	assert.Equal(t, time.Unix(1700000000, 0), angel.Added())

	assert.Equal(t, "Trip Hop", angel.Genre())

	part, ok := angel.File()
	require.True(t, ok)
	assert.Equal(t, "/library/parts/7/1700000000/file.flac", part.Key)
	assert.Equal(t, int64(42), part.Size)
	assert.Equal(t, Stream{Codec: "flac", StreamType: 2, BitDepth: 24, SamplingRate: 96000, Bitrate: 2298},
		part.AudioStream())

	media, ok := angel.FileMedia()
	require.True(t, ok)
	assert.Equal(t, "flac", media.AudioCodec)
	assert.Equal(t, 2304, media.Bitrate)

	teardrop := tracks[1]
	assert.Equal(t, "Massive Attack feat. Elizabeth Fraser", teardrop.Artist(), "the track artist wins")
	assert.Equal(t, 1998, teardrop.ReleaseYear(), "the album year fills in")
	assert.True(t, teardrop.Added().IsZero())

	assert.Empty(t, teardrop.Genre())

	_, ok = teardrop.File()
	assert.False(t, ok)

	_, ok = teardrop.FileMedia()
	assert.False(t, ok)
	assert.Equal(t, Stream{}, (&Part{}).AudioStream(), "a listed file carries no streams")
}

// TestFlexString covers IDs sent as numbers, strings, or nothing, and other values refused.
func TestFlexString(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{`7`: "7", `"8"`: "8", `null`: ""} {
		var id flexString

		require.NoError(t, id.UnmarshalJSON([]byte(raw)), raw)
		assert.Equal(t, want, string(id), raw)
	}

	var id flexString

	require.Error(t, id.UnmarshalJSON([]byte(`true`)))
	require.Error(t, id.UnmarshalJSON([]byte(`nope`)))
}

// TestStatusError covers the statuses gofi tells apart, and what each says went wrong.
func TestStatusError(t *testing.T) {
	t.Parallel()

	require.NoError(t, statusError(204))
	require.ErrorIs(t, statusError(401), ErrExpired)
	require.ErrorIs(t, statusError(statusTokenExpired), ErrExpired)
	require.ErrorIs(t, statusError(403), ErrForbidden)
	require.ErrorIs(t, statusError(404), ErrNotFound)
	require.ErrorIs(t, statusError(500), ErrBadResponse)

	assert.Equal(t, cause.SignIn, cause.Of(statusError(401)))
	assert.Equal(t, cause.Forbidden, cause.Of(statusError(403)))
	assert.Equal(t, cause.NotFound, cause.Of(statusError(404)))
	assert.Equal(t, cause.ServerError, cause.Of(statusError(500)))
}

// TestTransient covers trading a token for a transient one, on a client with the same server
// address.
func TestTransient(t *testing.T) {
	t.Parallel()

	fake := newFakePlex(t)
	server := newTestServer(t, fake, testServerToken)

	transient, err := server.Transient(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "transient-1", transient.token.Reveal())
	assert.Equal(t, server.base, transient.base)
	assert.Equal(t, testServerToken, server.token.Reveal(), "the original keeps its token")

	_, err = newTestServer(t, fake, "old").Transient(t.Context())
	require.ErrorIs(t, err, ErrExpired)
}
