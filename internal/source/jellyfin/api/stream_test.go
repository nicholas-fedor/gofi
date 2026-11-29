// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// jpegMagic is the start of every JPEG file, which the fake server sends as an album's cover.
const jpegMagic = "\xff\xd8\xff\xe0"

// TestPrimaryImage covers downloading an album's cover scaled to a size. The request carries the
// token in the Authorization header and an Accept header that asks for an image. It also covers
// the stored image when no size is asked for.
func TestPrimaryImage(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Items/album 1/Images/Primary" {
			http.NotFound(w, r)

			return
		}

		assert.Equal(t, "image/*", r.Header.Get("Accept"))

		query := r.URL.Query()

		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte(jpegMagic + query.Get("maxWidth") + "x" + query.Get("maxHeight")))
	})
	client := newClient(t, server, jellyfintest.ServerToken)

	img, err := client.PrimaryImage(t.Context(), "album 1", 300)
	require.NoError(t, err)
	assert.Equal(t, httpx.Image{Type: "image/jpeg", Data: []byte(jpegMagic + "300x300")}, img)

	img, err = client.PrimaryImage(t.Context(), "album 1", 0)
	require.NoError(t, err)
	assert.Equal(t, jpegMagic+"x", string(img.Data), "no size asks for the stored image")
}

// TestPrimaryImageFailures covers an item without a primary image, an empty ID, a refused
// token, and a server that answers with a document in place of the image.
func TestPrimaryImageFailures(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Items/page/Images/Primary" {
			writeJSON(w, `{"error":"odd"}`)

			return
		}

		http.NotFound(w, r)
	})

	// tests lists each request and the error it gives.
	tests := []struct {
		// wantErr is the error.
		wantErr error
		// name names the case.
		name string
		// id is the item ID.
		id string
		// token is the access token.
		token string
	}{
		{name: "no image", id: "bare", token: jellyfintest.ServerToken, wantErr: ErrNotFound},
		{name: "empty ID", id: "", token: jellyfintest.ServerToken, wantErr: ErrNotFound},
		{name: "refused token", id: "bare", token: "stale", wantErr: errBadCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			img, err := newClient(t, server, tt.token).PrimaryImage(t.Context(), tt.id, 300)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, img.Data)
			assert.NotContains(t, err.Error(), tt.token, "the token stays out of errors")
		})
	}

	t.Run("not an image", func(t *testing.T) {
		t.Parallel()

		img, err := newClient(t, server, jellyfintest.ServerToken).PrimaryImage(t.Context(), "page", 300)
		require.EqualError(t, err, `/Items/page/Images/Primary: the server did not send an image: "application/json"`)
		assert.Empty(t, img.Data)
	})
}
