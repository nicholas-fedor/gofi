// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// station serves an MP3 stream with ICY metadata to clients that ask for it.
//
// Parameters:
//   - t: the test.
//   - audio: the audio bytes.
//
// Returns:
//   - *httptest.Server: the station.
func station(t *testing.T, audio []byte) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/midi":
			w.Header().Set("Content-Type", "audio/midi")
		case "/gone":
			w.WriteHeader(http.StatusNotFound)

			return
		default:
			w.Header().Set("Content-Type", "audio/mpeg")
		}

		if r.Header.Get("Icy-Metadata") != "1" {
			_, _ = w.Write(audio)

			return
		}

		w.Header().Set("Icy-Metaint", strconv.Itoa(len(audio)/2))
		_, _ = w.Write(icyStream(audio, len(audio)/2, []string{"StreamTitle='Air - La femme d'argent';"}))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestOpen covers a station's audio arriving without its metadata and its title reaching the
// title box under the station's URL.
func TestOpen(t *testing.T) {
	t.Parallel()

	audio := bytes.Repeat([]byte("mp3!"), 100)
	server := station(t, audio)
	titles := NewTitles()

	stream, err := NewSource(httpx.NewClient(), titles).Open(t.Context(), server.URL+"/live")
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, audio, got)
	assert.Equal(t, "station.mp3", stream.Name)

	ref, title, ok := titles.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, server.URL+"/live", ref)
	assert.Equal(t, "Air - La femme d'argent", title)
}

// TestOpenRefusals covers a bad URL, a station that refuses, a format gofi cannot decode yet,
// and a station that is gone, with titles dropped when there is no box.
func TestOpenRefusals(t *testing.T) {
	t.Parallel()

	server := station(t, []byte("abcd"))
	source := NewSource(httpx.NewClient(), nil)
	ctx := t.Context()

	_, err := source.Open(ctx, "ftp://station.example/live")
	require.ErrorIs(t, err, ErrBadURL)

	_, err = source.Open(ctx, server.URL+"/gone")
	require.ErrorIs(t, err, ErrStation)

	_, err = source.Open(ctx, server.URL+"/midi")
	require.ErrorIs(t, err, ErrUnknownFormat)

	stream, err := source.Open(ctx, server.URL+"/live")
	require.NoError(t, err)

	_, err = io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	server.Close()

	_, err = source.Open(ctx, server.URL+"/live")
	require.Error(t, err)
}
