// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// TestUnknownTrack covers a report the server refused for a track it does not have, which is marked
// unknown. Another failure and no failure pass as they are.
func TestUnknownTrack(t *testing.T) {
	t.Parallel()

	notFound := errors.New("not found")
	other := errors.New("server error")

	err := UnknownTrack(fmt.Errorf("scrobble: %w", notFound), notFound)
	require.ErrorIs(t, err, ErrUnknownTrack)
	require.ErrorIs(t, err, notFound)

	assert.Same(t, other, UnknownTrack(other, notFound))
	assert.NoError(t, UnknownTrack(nil, notFound))
}

// TestCover covers turning a server's cover art download into a cover. It covers the image,
// and an item the server does not have or an empty image as no cover art. Any other failure passes through as it is.
func TestCover(t *testing.T) {
	t.Parallel()

	errMissing := errors.New("not found")

	body, mediaType, err := Cover(httpx.Image{Type: "image/webp", Data: []byte("RIFF")}, nil, errMissing)
	require.NoError(t, err)
	assert.Equal(t, "image/webp", mediaType)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(data))

	for _, failure := range []error{fmt.Errorf("item: %w", errMissing), httpx.ErrEmptyImage} {
		_, _, err = Cover(httpx.Image{Type: "", Data: nil}, failure, errMissing)
		require.ErrorIs(t, err, ErrNoArt, failure.Error())
		require.ErrorIs(t, err, failure)
	}

	page := httptest.NewRecorder()
	page.Header().Set("Content-Type", "text/html")

	_, notImage := httpx.ReadImage(page.Result(), 1<<10)
	require.EqualError(t, notImage, `the server did not send an image: "text/html"`)

	_, _, err = Cover(httpx.Image{Type: "", Data: nil}, notImage, errMissing)
	require.ErrorIs(t, err, notImage)
	require.NotErrorIs(t, err, ErrNoArt, "a page in place of an image is worth asking for again")
}

// TestNoAlbums covers a source that keeps playlists alone, which lists no albums by when they were
// added, and refuses every other order.
func TestNoAlbums(t *testing.T) {
	t.Parallel()

	page, err := NoAlbums(catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortAdded})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Album]{Items: nil, Total: 0}, page)

	for _, sort := range []catalog.AlbumSort{catalog.SortName, catalog.SortRandom} {
		_, err = NoAlbums(catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sort})
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort, "%+v", sort)
	}
}
