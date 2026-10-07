// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSourceOpen covers each media type opening a read-ahead stream named for its codec, an
// unknown type being refused, and a server error passing through.
func TestSourceOpen(t *testing.T) {
	t.Parallel()

	types := map[string]string{
		"flac": "audio/flac", "mp3": "audio/mpeg; charset=binary", "ogg": "application/ogg",
		"wav": "audio/x-wav", "aac": "audio/midi", "bad": "%%%",
	}

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "missing" {
			writeJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"gone"}}}`)

			return
		}

		w.Header().Set("Content-Type", types[id])
		_, _ = w.Write([]byte("audio:" + id))
	})
	source := NewSource(newClient(t, server, testPassword))

	for id, name := range map[string]string{"flac": "flac.flac", "mp3": "mp3.mp3", "ogg": "ogg.ogg", "wav": "wav.wav"} {
		stream, err := source.Open(t.Context(), id)
		require.NoError(t, err, id)

		body, err := io.ReadAll(stream.Body)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, "audio:"+id, string(body))
		assert.Equal(t, name, stream.Name)
	}

	_, err := source.Open(t.Context(), "aac")
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = source.Open(t.Context(), "bad")
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = source.Open(t.Context(), "missing")
	require.ErrorIs(t, err, ErrNotFound)
}
