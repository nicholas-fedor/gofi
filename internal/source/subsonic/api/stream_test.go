// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// pngMagic is the start of every PNG file, which the fake server sends as an album's cover.
const pngMagic = "\x89PNG\r\n\x1a\n"

// TestCoverArt covers downloading an album's cover at a size and at the stored size.
//
// It also covers the ways a server says it has none, which are an error body sent with status 200
// and a 404. A body that is not an image, a server error, and an error body without an error are
// failures.
func TestCoverArt(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/getCoverArt" {
			http.NotFound(w, r)

			return
		}

		query := r.URL.Query()

		switch query.Get("id") {
		case "al-1":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(pngMagic + query.Get("size")))
		case "gone":
			http.NotFound(w, r)
		case "down":
			w.WriteHeader(http.StatusBadGateway)
		case "page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>"))
		case "odd":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		default:
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"no art"}}}`)
		}
	})
	client := newClient(t, server, subsonictest.ServerPassword)
	ctx := t.Context()

	img, err := client.CoverArt(ctx, "al-1", 300)
	require.NoError(t, err)
	assert.Equal(t, httpx.Image{Type: "image/png", Data: []byte(pngMagic + "300")}, img)

	img, err = client.CoverArt(ctx, "al-1", 0)
	require.NoError(t, err)
	assert.Equal(t, pngMagic, string(img.Data), "no size asks for the stored image")

	// tests lists the IDs the server has no cover for, or fails on, and the error each gives.
	tests := []struct {
		// wantErr is the error.
		wantErr error
		// id is the cover art ID.
		id string
	}{
		{id: "missing", wantErr: ErrNotFound},
		{id: "gone", wantErr: ErrNotFound},
		{id: "down", wantErr: errBadResponse},
		{id: "odd", wantErr: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()

			_, err := client.CoverArt(t.Context(), tt.id, 300)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Contains(t, err.Error(), "getCoverArt")
		})
	}

	t.Run("page", func(t *testing.T) {
		t.Parallel()

		_, err := client.CoverArt(t.Context(), "page", 300)
		require.EqualError(t, err, `getCoverArt: the server did not send an image: "text/html"`)
	})
}

// TestCoverArtRedactsCredentials covers a server that cannot be reached. The failure gives the
// call's name and leaves out the signed query.
func TestCoverArtRedactsCredentials(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(http.ResponseWriter, *http.Request) {})
	client := newClient(t, server, subsonictest.ServerPassword)

	server.Close()

	_, err := client.CoverArt(t.Context(), "al-1", 300)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), client.auth.Token.Reveal(), "the token stays out of errors")
	assert.NotContains(t, err.Error(), "t=", "the query stays out of errors")
}
