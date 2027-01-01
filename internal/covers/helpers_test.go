// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"context"
	"image"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeFetcher is a source whose covers a test sets. It counts its fetches, and blocks each one
// until the test closes the gate or the context of the fetch ends. Its fields are set before the
// first fetch and not changed while one runs.
type fakeFetcher struct {
	// err, when set, is the failure of every fetch.
	err error
	// covers maps each album's ref to its encoded cover, where an album without one has no art.
	covers map[string][]byte
	// gate, when not nil, blocks each fetch until it closes.
	gate chan struct{}
	// ended records each blocked fetch whose context ended before gate closed.
	ended atomic.Int32
	// calls counts the fetches.
	calls atomic.Int32
	// panics makes every fetch panic.
	panics bool
}

var _ source.ArtFetcher = (*fakeFetcher)(nil)

// Art counts the fetch, waits for the gate, and returns the album's cover.
//
// Parameters:
//   - ctx: bounds the wait for the gate.
//   - album: the album's ref.
//
// Returns:
//   - io.ReadCloser: the cover.
//   - string: image/png, whatever the cover's format.
//   - error: the context's end, err, or [source.ErrNoArt] for an album without a cover.
func (f *fakeFetcher) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	f.calls.Add(1)

	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			f.ended.Add(1)

			return nil, "", ctx.Err()
		}
	}

	if f.panics {
		panic("the source broke")
	}

	if f.err != nil {
		return nil, "", f.err
	}

	cover, ok := f.covers[album]
	if !ok {
		return nil, "", source.ErrNoArt
	}

	return io.NopCloser(bytes.NewReader(cover)), "image/png", nil
}

// testOrigin returns the origin the tests give the albums.
//
// Returns:
//   - source.Origin: the origin, at revision 0.
func testOrigin() source.Origin {
	return source.Origin{Key: "subsonic:3", Revision: 0}
}

// fixture reads an image fixture from testdata.
//
// Parameters:
//   - tb: the test or benchmark.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func fixture(tb testing.TB, name string) []byte {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(tb, err)

	return data
}

// newTestCache returns a cache in a temporary directory with the options given, and the directory.
//
// Parameters:
//   - t: the test.
//   - opts: the options, whose Dir is replaced.
//
// Returns:
//   - *Cache: the cache.
//   - string: its directory.
func newTestCache(t *testing.T, opts Options) (*Cache, string) {
	t.Helper()

	opts.Dir = filepath.Join(t.TempDir(), "art")

	cache, err := New(opts)
	require.NoError(t, err)

	return cache, opts.Dir
}

// size returns an image's width and height.
//
// Parameters:
//   - img: the image.
//
// Returns:
//   - image.Point: the size.
func size(img image.Image) image.Point {
	return img.Bounds().Size()
}

// exists reports whether a file exists.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - bool: whether it exists.
func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
