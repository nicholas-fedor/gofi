// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"bytes"
	"image/png"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestThumb covers the thumbnail the fake makes for an album. It is a PNG that decodes, and it
// differs between albums.
func TestThumb(t *testing.T) {
	t.Parallel()

	img, err := png.Decode(bytes.NewReader(Thumb("320")))
	require.NoError(t, err)
	assert.Equal(t, thumbSide, img.Bounds().Dx())
	assert.Equal(t, thumbSide, img.Bounds().Dy())
	first, again := Thumb("320"), Thumb("320")
	assert.Equal(t, first, again, "an album's thumb stays the same")
	assert.NotEqual(t, first, Thumb("321"), "each album's thumb differs")
}

// TestServeThumb covers the server's thumbnails. An album has a PNG. A track, an artist, and an
// unknown item give 404, and a request that accepts only JSON gives 406.
func TestServeThumb(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	assert.Equal(t, string(Thumb("320")), get(t, fake, "/library/metadata/320/thumb"))

	for _, key := range []string{"330", "310", "999"} {
		status, _ := send(t, fake, http.MethodGet, "/library/metadata/"+key+"/thumb", fake.ServerToken())
		assert.Equal(t, http.StatusNotFound, status, key)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+"/library/metadata/320/thumb",
		http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Plex-Client-Identifier", testClient)
	req.Header.Set("X-Plex-Token", fake.ServerToken())
	req.Header.Set("Accept", "application/json")

	resp, err := fake.server.Client().Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusNotAcceptable, resp.StatusCode)
}

// TestAcceptsImages covers the Accept headers that allow an image. A missing header, any type, and
// an image type among others do. It also covers the ones that do not.
func TestAcceptsImages(t *testing.T) {
	t.Parallel()

	for accept, want := range map[string]bool{
		"":                             true,
		"*/*":                          true,
		"image/*":                      true,
		"application/json, image/webp": true,
		"application/json":             false,
		"text/html;;":                  false,
	} {
		assert.Equal(t, want, acceptsImages(accept), accept)
	}
}
