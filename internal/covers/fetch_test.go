// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestLoadSized covers an album's cover asked for a small picture:
//   - it is fetched from the source, kept as the part at its center that fills the picture, at the
//     picture's size, under a name of its own and without the whole cover.
//   - the second load for that picture is read from the disk.
//   - the whole cover is fetched once more, and is the file the desktop's media controls show.
//   - a cover for another small picture is then made from the whole cover, with no fetch.
//   - a picture with a side over the whole cover's is the whole cover.
func TestLoadSized(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{"al-1": encodePNG(t, 1000, 800)}}
	kept := func(picture image.Point) bool {
		return exists(filepath.Join(dir, fileName(picture, testOrigin(), "al-1")+pngExt))
	}

	img, err := cache.Load(t.Context(), src, testOrigin(), "al-1", image.Pt(160, 152))
	require.NoError(t, err)
	assert.Equal(t, image.Pt(160, 152), size(img))
	assert.True(t, kept(image.Pt(160, 152)))
	assert.False(t, kept(image.Pt(152, 160)), "a picture of another shape has a cover of its own")
	assert.False(t, kept(image.Point{}), "the whole cover is not kept for a small picture")

	_, shown := cache.Path(testOrigin(), "al-1")
	assert.False(t, shown, "the media controls show the whole cover alone")

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", image.Pt(160, 152))
	require.NoError(t, err, "the second load answers from the disk")
	assert.Equal(t, image.Pt(160, 152), size(img))

	img, err = cache.Load(t.Context(), src, testOrigin(), "al-1", image.Point{})
	require.NoError(t, err)
	assert.Equal(t, image.Pt(600, 480), size(img))
	assert.Equal(t, int32(2), src.calls.Load(), "the whole cover is fetched from the source")

	path, shown := cache.Path(testOrigin(), "al-1")
	assert.True(t, shown)
	assert.Equal(t, filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-1")+pngExt), path)

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", image.Pt(80, 80))
	require.NoError(t, err, "a smaller cover is made from the whole one")
	assert.Equal(t, image.Pt(80, 80), size(img))
	assert.True(t, kept(image.Pt(80, 80)))

	img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", image.Pt(4000, 4000))
	require.NoError(t, err, "a picture larger than the whole cover is drawn from it")
	assert.Equal(t, image.Pt(600, 480), size(img))
}

// TestPicture covers an album's cover asked for as the PNG file the cache keeps:
//   - a cover the cache does not hold is fetched, and its file is the picture a load returns.
//   - the second call returns the same file from the disk.
//   - an album without a cover is remembered as having none.
//   - a caller whose context ends leaves the fetch.
func TestPicture(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{"al-1": encodePNG(t, 1000, 800)}}
	picture := image.Pt(160, 152)

	file, err := cache.Picture(t.Context(), src, testOrigin(), "al-1", picture)
	require.NoError(t, err)

	onDisk, err := os.ReadFile(filepath.Join(dir, fileName(picture, testOrigin(), "al-1")+pngExt))
	require.NoError(t, err)
	assert.Equal(t, onDisk, file, "the file returned is the file kept")

	decoded, err := png.Decode(bytes.NewReader(file))
	require.NoError(t, err)

	loaded, err := cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", picture)
	require.NoError(t, err)
	assert.Equal(t, size(loaded), size(decoded))

	again, err := cache.Picture(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", picture)
	require.NoError(t, err, "the second call answers from the disk")
	assert.Equal(t, file, again)
	assert.Equal(t, int32(1), src.calls.Load())

	_, err = cache.Picture(t.Context(), src, testOrigin(), "al-2", picture)
	require.ErrorIs(t, err, source.ErrNoArt)

	_, err = cache.Picture(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-2", picture)
	require.ErrorIs(t, err, source.ErrNoArt, "an album without a cover is remembered")

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = cache.Picture(ended, &fakeFetcher{gate: make(chan struct{})}, testOrigin(), "al-3", picture)
	require.ErrorIs(t, err, context.Canceled)
}

// TestLoadSizedNoArt covers an album without a cover asked for at the size of a small picture.
// The source is asked once for each size, and a size asked for after the whole cover takes the
// whole cover's answer without asking.
func TestLoadSizedNoArt(t *testing.T) {
	t.Parallel()

	cache, _ := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{}}

	_, err := cache.Load(t.Context(), src, testOrigin(), "al-1", image.Pt(160, 160))
	require.ErrorIs(t, err, source.ErrNoArt)

	_, err = cache.Load(t.Context(), src, testOrigin(), "al-1", image.Pt(160, 160))
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(1), src.calls.Load(), "the album is remembered as having no cover at that size")

	_, err = cache.Load(t.Context(), src, testOrigin(), "al-1", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(2), src.calls.Load())

	_, err = cache.Load(t.Context(), src, testOrigin(), "al-1", image.Pt(80, 80))
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(2), src.calls.Load(), "the whole cover's answer serves another size")
}

// TestLoadFetchesFewAtOnce covers a screen of covers asked for at once. The cache fetches four from
// the source at a time while the rest wait for a turn. Every one loads once the source answers.
func TestLoadFetchesFewAtOnce(t *testing.T) {
	t.Parallel()

	const albums = 12

	cache, _ := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{}, gate: make(chan struct{})}

	for i := range albums {
		src.covers[fmt.Sprintf("al-%d", i)] = encodePNG(t, 10, 10)
	}

	var loads sync.WaitGroup

	failures := make(chan error, albums)

	for i := range albums {
		loads.Go(func() {
			_, err := cache.Load(t.Context(), src, testOrigin(), fmt.Sprintf("al-%d", i), image.Point{})
			failures <- err
		})
	}

	require.Eventually(t, func() bool { return src.calls.Load() == maxFetches }, time.Second, time.Millisecond)

	// Without the limit, the covers waiting for a turn would call the source within this time.
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, int32(maxFetches), src.calls.Load(), "the rest wait for a turn")

	close(src.gate)
	loads.Wait()
	close(failures)

	for err := range failures {
		require.NoError(t, err)
	}

	assert.Equal(t, int32(albums), src.calls.Load())
}
