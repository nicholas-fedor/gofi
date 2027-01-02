// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// errOffline is the failure of a source that cannot be reached.
var errOffline = errors.New("the server is offline")

// TestNew covers a cache without a directory, the defaults of the limits left at zero, and
// limits that are set.
func TestNew(t *testing.T) {
	t.Parallel()

	_, err := New(Options{Dir: "", Budget: 0, MissTTL: 0, Timeout: 0})
	require.ErrorIs(t, err, errNoDir)

	cache, err := New(Options{Dir: "art", Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)
	assert.Equal(t, int64(defaultBudget), cache.budget)
	assert.Equal(t, defaultMissTTL, cache.missTTL)
	assert.Equal(t, defaultTimeout, cache.timeout)

	cache, err = New(Options{Dir: "art", Budget: 1, MissTTL: time.Minute, Timeout: time.Second})
	require.NoError(t, err)
	assert.Equal(t, int64(1), cache.budget)
	assert.Equal(t, time.Minute, cache.missTTL)
	assert.Equal(t, time.Second, cache.timeout)
}

// TestDecodeWaitsForRoom covers a decode waiting while the covers being decoded leave it no room.
// It gives up when its context ends, decodes once room frees, and gives its own room back.
func TestDecodeWaitsForRoom(t *testing.T) {
	t.Parallel()

	cache, err := New(Options{Dir: t.TempDir(), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	require.NoError(t, cache.decodes.Acquire(t.Context(), decodePixels))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = cache.decode(ctx, encodePNG(t, 10, 10), image.Point{})
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, errBadImage, "a decode that never ran says nothing of the image")

	cache.decodes.Release(decodePixels)

	img, err := cache.decode(t.Context(), encodePNG(t, 10, 10), image.Point{})
	require.NoError(t, err)
	assert.Equal(t, 10, img.Bounds().Dx())
	assert.True(t, cache.decodes.TryAcquire(decodePixels), "the decode gives its room back")
}

// TestRoom covers the room an image takes while it decodes. An image takes its pixels, and bytes
// that are no image take at least one. An image of more pixels than fit takes the whole room.
func TestRoom(t *testing.T) {
	t.Parallel()

	cache, err := New(Options{Dir: t.TempDir(), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	small, err := cache.room(t.Context(), 100)
	require.NoError(t, err)
	assert.False(t, cache.decodes.TryAcquire(decodePixels), "the image holds some of the room")
	assert.True(t, cache.decodes.TryAcquire(decodePixels-100), "and leaves the rest")

	cache.decodes.Release(decodePixels - 100)
	small()

	none, err := cache.room(t.Context(), 0)
	require.NoError(t, err)
	assert.False(t, cache.decodes.TryAcquire(decodePixels))

	none()

	huge, err := cache.room(t.Context(), 2*decodePixels)
	require.NoError(t, err)
	assert.False(t, cache.decodes.TryAcquire(1), "an image larger than the room takes all of it")

	huge()
	assert.True(t, cache.decodes.TryAcquire(decodePixels))

	assert.Equal(t, 100, pixelsOf(encodePNG(t, 10, 10)))
	assert.Zero(t, pixelsOf([]byte("no image")))
}

// TestLoadKeepsCover covers fetching covers once and answering from the disk afterwards. A PNG
// wider than the cache keeps is scaled down to 600 pixels wide. A JPEG and a WebP smaller than that
// keep their size, whatever media type the source gave.
func TestLoadKeepsCover(t *testing.T) {
	t.Parallel()

	// tests lists each cover and the size the cache keeps it at.
	tests := []struct {
		// file is the fixture.
		file string
		// want is the kept size.
		want image.Point
	}{
		{file: "cover.png", want: image.Pt(600, 450)},
		{file: "cover.jpg", want: image.Pt(64, 48)},
		{file: "cover.webp", want: image.Pt(16, 16)},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()

			cache, dir := newTestCache(t, Options{})
			src := &fakeFetcher{covers: map[string][]byte{"al-1": fixture(t, tt.file)}}

			img, err := cache.Load(t.Context(), src, testOrigin(), "al-1", image.Point{})
			require.NoError(t, err)
			assert.Equal(t, tt.want, size(img))
			assert.True(t, exists(filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-1")+pngExt)))

			img, err = cache.Load(t.Context(), &fakeFetcher{err: errOffline}, testOrigin(), "al-1", image.Point{})
			require.NoError(t, err, "the second load answers from the disk")
			assert.Equal(t, tt.want, size(img))
			assert.Equal(t, int32(1), src.calls.Load())
		})
	}
}

// TestLoadRemembersNoArt covers an album without a cover. The source is asked once and the
// answer is kept for the TTL. Once the TTL passes, the source is asked again.
func TestLoadRemembersNoArt(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, dir := newTestCache(t, Options{MissTTL: time.Hour})
		src := &fakeFetcher{}

		_, err := cache.Load(t.Context(), src, testOrigin(), "al-2", image.Point{})
		require.ErrorIs(t, err, source.ErrNoArt)
		assert.True(t, exists(filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-2")+missExt)))

		time.Sleep(59 * time.Minute)

		_, err = cache.Load(t.Context(), src, testOrigin(), "al-2", image.Point{})
		require.ErrorIs(t, err, source.ErrNoArt)
		assert.Equal(t, int32(1), src.calls.Load(), "a fresh miss answers without asking")

		time.Sleep(2 * time.Minute)

		_, err = cache.Load(t.Context(), src, testOrigin(), "al-2", image.Point{})
		require.ErrorIs(t, err, source.ErrNoArt)
		assert.Equal(t, int32(2), src.calls.Load(), "a stale miss asks again")
	})
}

// TestLoadBadImage covers a cover that does not decode. It is remembered as no cover art, because
// fetching it again gives the same bytes.
func TestLoadBadImage(t *testing.T) {
	t.Parallel()

	cache, _ := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{"al-3": []byte("<html>not an image</html>")}}

	_, err := cache.Load(t.Context(), src, testOrigin(), "al-3", image.Point{})
	require.ErrorIs(t, err, errBadImage)
	require.ErrorIs(t, err, source.ErrNoArt)

	_, err = cache.Load(t.Context(), src, testOrigin(), "al-3", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)
	assert.Equal(t, int32(1), src.calls.Load())
}

// TestLoadFailureNotRemembered covers a source that fails for another reason, which is asked again
// on the next load.
func TestLoadFailureNotRemembered(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	src := &fakeFetcher{err: errOffline}

	for range 2 {
		_, err := cache.Load(t.Context(), src, testOrigin(), "al-4", image.Point{})
		require.ErrorIs(t, err, errOffline)
		require.NotErrorIs(t, err, source.ErrNoArt)
	}

	assert.Equal(t, int32(2), src.calls.Load())
	assert.False(t, exists(filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-4")+missExt)))
}

// TestLoadShared covers callers asking for the same cover at once. One fetch serves them all,
// and each gets the same image.
func TestLoadShared(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, _ := newTestCache(t, Options{})
		src := &fakeFetcher{covers: map[string][]byte{"al-5": fixture(t, "cover.jpg")}, gate: make(chan struct{})}

		const callers = 4

		var (
			wg   sync.WaitGroup
			imgs [callers]image.Image
			errs [callers]error
		)

		for i := range callers {
			wg.Go(func() { imgs[i], errs[i] = cache.Load(t.Context(), src, testOrigin(), "al-5", image.Point{}) })
		}

		synctest.Wait()
		assert.Equal(t, int32(1), src.calls.Load(), "one fetch while every caller waits")

		close(src.gate)
		wg.Wait()

		for i := range callers {
			require.NoError(t, errs[i])
			assert.Same(t, imgs[0], imgs[i])
		}
	})
}

// TestLoadCallerLeaves covers a caller that gives up while another waits. It gets its context's
// end, and the fetch carries on for the other.
func TestLoadCallerLeaves(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, _ := newTestCache(t, Options{})
		src := &fakeFetcher{covers: map[string][]byte{"al-6": fixture(t, "cover.jpg")}, gate: make(chan struct{})}
		leaving, leave := context.WithCancel(t.Context())

		var (
			wg                 sync.WaitGroup
			kept               image.Image
			leftErr, waitedErr error
		)

		wg.Go(func() { _, leftErr = cache.Load(leaving, src, testOrigin(), "al-6", image.Point{}) })
		wg.Go(func() { kept, waitedErr = cache.Load(t.Context(), src, testOrigin(), "al-6", image.Point{}) })

		synctest.Wait()
		leave()
		synctest.Wait()
		close(src.gate)
		wg.Wait()

		require.ErrorIs(t, leftErr, context.Canceled)
		require.NoError(t, waitedErr)
		assert.Equal(t, image.Pt(64, 48), size(kept))
		assert.Equal(t, int32(1), src.calls.Load())
		assert.Zero(t, src.ended.Load(), "the fetch outlives the caller that left")
	})
}

// TestLoadLastCallerLeaves covers the last caller giving up. The fetch ends, nothing is remembered,
// and the next load starts a new fetch.
func TestLoadLastCallerLeaves(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, dir := newTestCache(t, Options{})
		src := &fakeFetcher{covers: map[string][]byte{"al-7": fixture(t, "cover.jpg")}, gate: make(chan struct{})}
		ctx, cancel := context.WithCancel(t.Context())

		go func() {
			synctest.Wait()
			cancel()
		}()

		_, err := cache.Load(ctx, src, testOrigin(), "al-7", image.Point{})
		require.ErrorIs(t, err, context.Canceled)

		cache.Wait()
		assert.Equal(t, int32(1), src.ended.Load(), "the fetch ends with its last caller")
		assert.False(t, exists(filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-7")+missExt)))

		close(src.gate)

		img, err := cache.Load(t.Context(), src, testOrigin(), "al-7", image.Point{})
		require.NoError(t, err)
		assert.Equal(t, image.Pt(64, 48), size(img))
		assert.Equal(t, int32(2), src.calls.Load())
	})
}

// TestLoadTimeout covers a source that does not answer within the timeout. The load fails with
// the deadline, and nothing is remembered.
func TestLoadTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, dir := newTestCache(t, Options{Timeout: 5 * time.Second})
		src := &fakeFetcher{gate: make(chan struct{})}
		start := time.Now()

		_, err := cache.Load(t.Context(), src, testOrigin(), "al-8", image.Point{})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 5*time.Second, time.Since(start))
		assert.False(t, exists(filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-8")+missExt)))
	})
}

// TestLoadPanic covers a source that panics. The load fails, and the program carries on.
func TestLoadPanic(t *testing.T) {
	t.Parallel()

	cache, _ := newTestCache(t, Options{})

	_, err := cache.Load(t.Context(), &fakeFetcher{panics: true}, testOrigin(), "al-9", image.Point{})
	require.ErrorIs(t, err, errPanic)
	assert.Contains(t, err.Error(), "the source broke")
}

// TestLoadCorruptCachedFile covers a kept cover that does not decode, which is fetched again and
// replaced.
func TestLoadCorruptCachedFile(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	path := filepath.Join(dir, fileName(image.Point{}, testOrigin(), "al-10")+pngExt)

	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(path, []byte(pngMagic+"truncated"), 0o600))

	src := &fakeFetcher{covers: map[string][]byte{"al-10": fixture(t, "cover.jpg")}}

	img, err := cache.Load(t.Context(), src, testOrigin(), "al-10", image.Point{})
	require.NoError(t, err)
	assert.Equal(t, image.Pt(64, 48), size(img))
	assert.Equal(t, int32(1), src.calls.Load())

	kept, err := os.ReadFile(path)
	require.NoError(t, err)

	_, err = decodeImage(kept, source.ArtLimit)
	require.NoError(t, err, "the cover was replaced")
}

// TestLoadStoreFailure covers a cache directory that cannot be written. The cover is still
// returned, and it is fetched again next time.
func TestLoadStoreFailure(t *testing.T) {
	t.Parallel()

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	cache, err := New(Options{Dir: filepath.Join(blocked, "art"), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	src := &fakeFetcher{covers: map[string][]byte{"al-11": fixture(t, "cover.jpg")}}

	for range 2 {
		img, loadErr := cache.Load(t.Context(), src, testOrigin(), "al-11", image.Point{})
		require.NoError(t, loadErr)
		assert.Equal(t, image.Pt(64, 48), size(img))
	}

	assert.Equal(t, int32(2), src.calls.Load())
}

// TestStored covers the news of a stored cover:
//   - every caller hears of it.
//   - covers stored before the caller took the news are told of once.
//   - the channel closes once the caller's context ends.
func TestStored(t *testing.T) {
	t.Parallel()

	c, err := New(Options{Dir: t.TempDir(), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	first, second := c.Stored(ctx), c.Stored(t.Context())

	cover := image.NewRGBA(image.Rect(0, 0, 4, 4))

	c.keep("one", cover)
	c.keep("two", cover)

	for _, stored := range []<-chan struct{}{first, second} {
		_, ok := <-stored
		require.True(t, ok)

		select {
		case <-stored:
			require.Fail(t, "two covers stored meanwhile are told of once")
		default:
		}
	}

	cancel()

	_, open := <-first
	assert.False(t, open, "the channel closes once the context ends")

	c.mu.Lock()
	assert.Len(t, c.watchers, 1, "the ended subscription is gone")
	c.mu.Unlock()
}
