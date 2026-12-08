// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestLoadSized covers an album's cover asked for at the size of a small picture:
//   - it is fetched from the source, scaled until its shorter side is the picture's, and kept
//     under a name of its own, without the whole cover.
//   - the second load at that size answers from the disk.
//   - the whole cover is fetched once more, and is the file the desktop's media controls show.
//   - a cover at another small size is then made from the whole cover, with no fetch.
//   - a side of the whole cover's size or more is the whole cover.
func TestLoadSized(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{"al-1": encodePNG(t, 1000, 800)}}
	kept := func(side int) bool {
		return exists(filepath.Join(dir, fileName(side, testKey, "al-1")+pngExt))
	}

	img, err := cache.Load(t.Context(), src, testKey, "al-1", 160)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(200, 160), size(img))
	assert.True(t, kept(160))
	assert.False(t, kept(source.ArtSize), "the whole cover is not kept for a small picture")

	_, shown := cache.Path(testKey, "al-1")
	assert.False(t, shown, "the media controls show the whole cover alone")

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testKey, "al-1", 160)
	require.NoError(t, err, "the second load answers from the disk")
	assert.Equal(t, image.Pt(200, 160), size(img))

	img, err = cache.Load(t.Context(), src, testKey, "al-1", 0)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(600, 480), size(img))
	assert.Equal(t, int32(2), src.calls.Load(), "the whole cover is fetched from the source")

	path, shown := cache.Path(testKey, "al-1")
	assert.True(t, shown)
	assert.Equal(t, filepath.Join(dir, fileName(source.ArtSize, testKey, "al-1")+pngExt), path)

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testKey, "al-1", 80)
	require.NoError(t, err, "a smaller cover is made from the whole one")
	assert.Equal(t, image.Pt(100, 80), size(img))
	assert.True(t, kept(80))

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testKey, "al-1", 4000)
	require.NoError(t, err, "a picture larger than the whole cover is drawn from it")
	assert.Equal(t, image.Pt(600, 480), size(img))
}

// TestLoadSizedNoArt covers an album without a cover asked for at the size of a small picture.
// The source is asked once for each size, and a size asked for after the whole cover takes the
// whole cover's answer without asking.
func TestLoadSizedNoArt(t *testing.T) {
	t.Parallel()

	cache, _ := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{}}

	_, err := cache.Load(t.Context(), src, testKey, "al-1", 160)
	require.ErrorIs(t, err, source.ErrNoArt)

	_, err = cache.Load(t.Context(), src, testKey, "al-1", 160)
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(1), src.calls.Load(), "the album is remembered as having no cover at that size")

	_, err = cache.Load(t.Context(), src, testKey, "al-1", 0)
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(2), src.calls.Load())

	_, err = cache.Load(t.Context(), src, testKey, "al-1", 80)
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(2), src.calls.Load(), "the whole cover's answer serves another size")
}
