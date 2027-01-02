// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errFill is the failure of a cache file's content that cannot be written.
var errFill = errors.New("disk full")

// TestFileName covers naming cache files with a stable hexadecimal SHA-256. The name differs by
// key, by revision, and by album. No shift of bytes between the key and the album makes two names alike.
//
// The name of a source at revision 0 is fixed. A change of it would leave every kept cover unused.
func TestFileName(t *testing.T) {
	t.Parallel()

	name := fileName(image.Point{}, source.Origin{Key: "local"}, "Massive Attack\x1fMezzanine")
	assert.Len(t, name, 64)
	assert.Equal(t, name, fileName(image.Point{}, source.Origin{Key: "local"}, "Massive Attack\x1fMezzanine"))
	assert.NotEqual(t, name, fileName(image.Point{}, source.Origin{Key: "subsonic:3"}, "Massive Attack\x1fMezzanine"))
	assert.Equal(t, "63497ac5f4d30ec21d220626ad0b2f998b40ddc7c980669931b5237c1e97b2ba", name)

	edited := fileName(image.Point{}, source.Origin{Key: "local", Revision: 1}, "Massive Attack\x1fMezzanine")
	assert.NotEqual(t, name, edited)
	assert.NotEqual(t, edited, fileName(image.Point{}, source.Origin{Key: "local", Revision: 2}, "Massive Attack\x1fMezzanine"))
	assert.NotEqual(t, fileName(image.Point{}, source.Origin{Key: "a"}, "bc"), fileName(image.Point{}, source.Origin{Key: "ab"}, "c"))
	assert.NotContains(t, name, "Mezzanine")
}

// TestCachePath covers finding the file of a kept cover without fetching it:
//   - nothing before the cover is loaded.
//   - the PNG file once it is, which decodes to the cover the load returned.
//   - nothing for an album remembered as having no cover or for one another source keeps.
func TestCachePath(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})
	src := &fakeFetcher{covers: map[string][]byte{"a": fixture(t, "cover.png")}}

	_, ok := cache.Path(testOrigin(), "a")
	assert.False(t, ok, "a cover not loaded yet has no file")
	assert.Zero(t, src.calls.Load(), "finding the file fetches nothing")

	img, err := cache.Load(t.Context(), src, testOrigin(), "a", image.Point{})
	require.NoError(t, err)

	path, ok := cache.Path(testOrigin(), "a")
	require.True(t, ok)
	assert.Equal(t, filepath.Join(dir, fileName(image.Point{}, testOrigin(), "a")+pngExt), path)

	file, err := os.Open(path)
	require.NoError(t, err)

	defer file.Close()

	kept, err := png.Decode(file)
	require.NoError(t, err)
	assert.Equal(t, img.Bounds(), kept.Bounds())

	_, err = cache.Load(t.Context(), src, testOrigin(), "b", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)

	_, ok = cache.Path(testOrigin(), "b")
	assert.False(t, ok, "an album without a cover has no file")

	_, ok = cache.Path(source.Origin{Key: "local"}, "a")
	assert.False(t, ok, "another source's album is another cover")
}

// TestCacheEditedSource covers a source edited to another server that gives other albums the same refs. A
// cover and a missing cover of the server before say nothing of the new one, which is asked for both.
func TestCacheEditedSource(t *testing.T) {
	t.Parallel()

	cache, _ := newTestCache(t, Options{})
	before := &fakeFetcher{covers: map[string][]byte{"a": fixture(t, "cover.png")}}
	after := &fakeFetcher{covers: map[string][]byte{"b": fixture(t, "cover.png")}}
	edited := testOrigin()
	edited.Revision++

	_, err := cache.Load(t.Context(), before, testOrigin(), "a", image.Point{})
	require.NoError(t, err)

	_, err = cache.Load(t.Context(), before, testOrigin(), "b", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)

	_, ok := cache.Path(edited, "a")
	assert.False(t, ok)

	_, err = cache.Load(t.Context(), after, edited, "a", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt, "the new server's album has no cover")

	_, err = cache.Load(t.Context(), after, edited, "b", image.Point{})
	require.NoError(t, err)
	assert.Equal(t, int32(2), after.calls.Load())
}

// TestTrimEvictsLeastRecentlyUsed covers the size budget. Once a third cover does not fit, the
// cover used longest ago goes. A load of an older cover makes the other one the one used
// longest ago.
func TestTrimEvictsLeastRecentlyUsed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cover := fixture(t, "cover.jpg")
		img, err := decodeImage(cover, source.ArtLimit)
		require.NoError(t, err)

		var encoded bytes.Buffer

		require.NoError(t, png.Encode(&encoded, shrink(img, image.Point{})))

		kept := int64(encoded.Len())
		cache, dir := newTestCache(t, Options{Budget: 2*kept + kept/2})
		src := &fakeFetcher{covers: map[string][]byte{"a": cover, "b": cover, "c": cover}}
		path := func(album string) string {
			return filepath.Join(dir, fileName(image.Point{}, testOrigin(), album)+pngExt)
		}

		for _, album := range []string{"a", "b", "a", "c"} {
			_, err = cache.Load(t.Context(), src, testOrigin(), album, image.Point{})
			require.NoError(t, err)

			time.Sleep(time.Second)
		}

		assert.True(t, exists(path("a")), "a was used after b")
		assert.False(t, exists(path("b")), "b was used longest ago")
		assert.True(t, exists(path("c")), "the cover just written stays")
		assert.Equal(t, int32(3), src.calls.Load())
	})
}

// TestTrimRemovesLeftovers covers the temporary files older than an hour and the stale markers that
// eviction removes whatever the budget. Fresh ones, files that are not the cache's own, and folders
// stay.
func TestTrimRemovesLeftovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cache, dir := newTestCache(t, Options{MissTTL: time.Hour})
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub.png"), 0o700))

		now := time.Now()
		files := map[string]time.Time{
			tempPrefix + "old":  now.Add(-2 * time.Hour),
			tempPrefix + "new":  now.Add(-time.Minute),
			"stale" + missExt:   now.Add(-2 * time.Hour),
			"fresh" + missExt:   now.Add(-time.Minute),
			"notes.txt":         now.Add(-48 * time.Hour),
			"kept" + pngExt:     now.Add(-48 * time.Hour),
			"oversize" + pngExt: now,
		}

		for name, modified := range files {
			path := filepath.Join(dir, name)
			require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
			require.NoError(t, os.Chtimes(path, modified, modified))
		}

		cache.trim("oversize"+pngExt, 1)

		for name, want := range map[string]bool{
			tempPrefix + "old": false, tempPrefix + "new": true, "stale" + missExt: false, "fresh" + missExt: true,
			"notes.txt": true, "kept" + pngExt: true, "oversize" + pngExt: true, "sub.png": true,
		} {
			assert.Equal(t, want, exists(filepath.Join(dir, name)), name)
		}
	})
}

// TestTrimCounts covers trimming once the cache has been swept. Writes within the budget only
// add to the count and leave the files alone. A write that takes the count over the budget
// sweeps the cache again and evicts the oldest cover.
func TestTrimCounts(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{Budget: 10})
	require.NoError(t, os.MkdirAll(dir, 0o700))

	old := time.Now().Add(-48 * time.Hour)
	write := func(name string, size int) {
		t.Helper()

		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, make([]byte, size), 0o600))
		require.NoError(t, os.Chtimes(path, old, old))
		old = old.Add(time.Hour)
	}

	write("a"+pngExt, 4)
	cache.trim("a"+pngExt, 4)
	assert.Equal(t, int64(4), cache.used.Load(), "the first trim sweeps")

	write(tempPrefix+"left", 1)
	write("b"+pngExt, 4)
	cache.trim("b"+pngExt, 4)
	assert.True(t, exists(filepath.Join(dir, tempPrefix+"left")), "a trim within the budget sweeps nothing")
	assert.Equal(t, int64(8), cache.used.Load())

	write("c"+pngExt, 4)
	cache.trim("c"+pngExt, 4)
	assert.False(t, exists(filepath.Join(dir, tempPrefix+"left")), "a trim over the budget sweeps")
	assert.False(t, exists(filepath.Join(dir, "a"+pngExt)), "the oldest cover goes")
	assert.True(t, exists(filepath.Join(dir, "b"+pngExt)))
	assert.Equal(t, int64(8), cache.used.Load())
}

// TestTrimMissingDir covers trimming a cache whose directory does not exist yet.
func TestTrimMissingDir(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})

	cache.trim("", 0)
	assert.False(t, exists(dir))
}

// TestWrite covers writing a cache file atomically:
//   - the content lands under its name with no temporary file left.
//   - the directory and the file are readable by the owner only, where the OS has Unix permissions.
//   - a failure to fill or to rename the file leaves nothing behind.
func TestWrite(t *testing.T) {
	t.Parallel()

	cache, dir := newTestCache(t, Options{})

	require.NoError(t, cache.write("ok"+pngExt, func(w io.Writer) error {
		_, err := w.Write([]byte("cover"))

		return err
	}))

	data, err := os.ReadFile(filepath.Join(dir, "ok"+pngExt))
	require.NoError(t, err)
	assert.Equal(t, "cover", string(data))

	for path, want := range map[string]os.FileMode{dir: dirMode, filepath.Join(dir, "ok"+pngExt): 0o600} {
		info, statErr := os.Stat(path)
		require.NoError(t, statErr)
		dirstest.AssertMode(t, want, info, path)
	}

	err = cache.write("full"+pngExt, func(io.Writer) error { return errFill })
	require.ErrorIs(t, err, errFill)

	require.NoError(t, os.Mkdir(filepath.Join(dir, "taken"+pngExt), 0o700))

	err = cache.write("taken"+pngExt, func(io.Writer) error { return nil })
	require.Error(t, err, "a folder in the way fails the rename")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	assert.ElementsMatch(t, []string{"ok" + pngExt, "taken" + pngExt}, names, "no temporary file is left")
}

// TestWriteNoDir covers a cache directory that cannot be created, or created but not written. Windows
// lets a user write into a folder marked read-only.
func TestWriteNoDir(t *testing.T) {
	t.Parallel()

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	cache, err := New(Options{Dir: filepath.Join(blocked, "art"), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)
	require.Error(t, cache.write("x"+pngExt, func(io.Writer) error { return nil }))

	readOnly := filepath.Join(t.TempDir(), "art")
	require.NoError(t, os.Mkdir(readOnly, 0o500))

	cache, err = New(Options{Dir: readOnly, Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		require.Error(t, cache.write("x"+pngExt, func(io.Writer) error { return nil }))
	}
}
