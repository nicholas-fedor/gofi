// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSongLength covers a song's length in seconds, and a song whose length is unknown.
func TestSongLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 379*time.Second, (&Song{Duration: 379}).Length())
	assert.Zero(t, (&Song{}).Length())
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
