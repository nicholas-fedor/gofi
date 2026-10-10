// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestThumb covers downloading an album's thumbnail from the fake server, which refuses a token
// in the URL and a request that does not accept images, and answers 404 for a track.
func TestThumb(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	server := newFakeServer(t, fake)

	img, err := server.Thumb(t.Context(), "320")
	require.NoError(t, err)
	assert.Equal(t, httpx.Image{Type: "image/png", Data: plextest.Thumb("320")}, img)

	_, err = server.Thumb(t.Context(), "330")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestThumbFailures covers a key that is not a Plex key, which sends no request, a refused
// token, and a server that answers with a document in place of the image.
func TestThumbFailures(t *testing.T) {
	t.Parallel()

	_, err := refusingServer(t).Thumb(t.Context(), "../32")
	require.ErrorIs(t, err, ErrBadKey)

	_, err = cannedServer(t, statusTokenExpired, "").Thumb(t.Context(), "320")
	require.ErrorIs(t, err, ErrExpired)

	_, err = cannedServer(t, http.StatusOK, `{"MediaContainer":{}}`).Thumb(t.Context(), "320")
	require.ErrorIs(t, err, httpx.ErrNotImage)
	assert.NotContains(t, err.Error(), testServerToken, "the token stays out of errors")
}
