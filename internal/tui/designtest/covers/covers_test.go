// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"context"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// TestLoader covers the loader serving covers and recording each load.
//
// A known album's cover loads, and an album without one fails with [source.ErrNoArt]. Err fails
// every load, and an ended context fails with its error.
func TestLoader(t *testing.T) {
	t.Parallel()

	src := sourcemocks.NewMockArtFetcher(t)
	loader := Known()

	img, err := loader.Load(t.Context(), src, source.Origin{Key: source.LocalKey}, CoverRef, image.Point{})
	require.NoError(t, err)
	assert.Equal(t, Quadrants(), img)

	_, err = loader.Load(t.Context(), src, source.Origin{Key: source.LocalKey}, BareRef, image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)

	offline := errors.New("offline")
	loader.Err = offline

	_, err = loader.Load(t.Context(), src, source.Origin{Key: source.LocalKey}, CoverRef, image.Point{})
	require.ErrorIs(t, err, offline)

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = loader.Load(ended, src, source.Origin{Key: source.LocalKey}, CoverRef, image.Point{})
	require.ErrorIs(t, err, context.Canceled)

	key := source.LocalKey + "/"
	assert.Equal(t, []string{key + CoverRef, key + BareRef, key + CoverRef, key + CoverRef}, loader.Loads)
	assert.Equal(t, []source.ArtFetcher{src, src, src, src}, loader.Srcs)
	assert.Equal(t, []error{nil, nil, nil, context.Canceled}, loader.CtxErrs)
}

// TestAlbums covers the order of the albums and their source.
//
// Mezzanine comes first and Blue Lines second, before the fillers, and every album is local.
func TestAlbums(t *testing.T) {
	t.Parallel()

	albums := Albums(2)
	require.Len(t, albums, 4)

	assert.Equal(t, CoverRef, albums[0].Ref)
	assert.Equal(t, "Mezzanine", albums[0].Title)
	assert.Equal(t, BareRef, albums[1].Ref)
	assert.Equal(t, "Blue Lines", albums[1].Title)
	assert.NotEqual(t, albums[2].Ref, albums[3].Ref, "each filler has a ref of its own")

	for _, album := range albums {
		assert.Equal(t, source.LocalKey, album.Source)
	}

	assert.Len(t, Albums(0), 2)
}

// TestSource covers the source listing the albums it is given.
//
// It is the local files, and it is connected.
func TestSource(t *testing.T) {
	t.Parallel()

	conn := Source(t, Albums(1))
	assert.Equal(t, source.LocalKey, conn.Key)
	assert.Equal(t, source.StatusConnected, conn.Status)
	assert.NotNil(t, conn.Art)

	page, err := conn.Browser.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, Albums(1), page.Items)
	assert.Equal(t, 3, page.Total)
}

// TestQuadrants covers the cover's size and the color of each quarter.
func TestQuadrants(t *testing.T) {
	t.Parallel()

	img := Quadrants()
	assert.Equal(t, image.Rect(0, 0, 32, 32), img.Bounds())

	corners := map[image.Point]color.RGBA{
		{X: 0, Y: 0}:   {R: 0xE0, G: 0x11, B: 0x5F, A: 0xFF},
		{X: 31, Y: 0}:  {R: 0x11, G: 0xE0, B: 0x5F, A: 0xFF},
		{X: 0, Y: 31}:  {R: 0x11, G: 0x5F, B: 0xE0, A: 0xFF},
		{X: 31, Y: 31}: {R: 0xE0, G: 0xC0, B: 0x11, A: 0xFF},
	}

	for at, want := range corners {
		assert.Equal(t, want, img.RGBAAt(at.X, at.Y), "the quarter at %v", at)
	}
}

// TestPlaying covers the state playing Angel from the album and source it is given.
func TestPlaying(t *testing.T) {
	t.Parallel()

	st := Playing(source.LocalKey, CoverRef)

	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, "Angel", item.Title)
	assert.Equal(t, source.LocalKey, item.Source)
	assert.Equal(t, CoverRef, item.AlbumRef)
	assert.Equal(t, playback.StatusPlaying, st.Status)
}
