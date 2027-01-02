// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers_test

import (
	"bytes"
	"context"
	"image"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fileSource serves covers from files, by album ref.
type fileSource map[string]string

// Art opens the album's cover file.
//
// Parameters:
//   - album: the album's ref.
//
// Returns:
//   - io.ReadCloser: the cover.
//   - string: the media type, which is left out.
//   - error: [source.ErrNoArt] for an album with no file, or the read failure.
func (s fileSource) Art(_ context.Context, album string) (io.ReadCloser, string, error) {
	path, ok := s[album]
	if !ok {
		return nil, "", source.ErrNoArt
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}

	return io.NopCloser(bytes.NewReader(data)), "", nil
}

// TestCacheAcrossRuns covers a later run of gofi finding the scaled cover and the album without one
// in the same directory, so neither asks its source again.
func TestCacheAcrossRuns(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "art")
	src := fileSource{"Mezzanine": filepath.Join("testdata", "cover.png")}

	first, err := covers.New(covers.Options{Dir: dir, Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	img, err := first.Load(t.Context(), src, source.Origin{Key: "local"}, "Mezzanine", image.Point{})
	require.NoError(t, err)
	assert.Equal(t, image.Pt(600, 450), img.Bounds().Size())

	_, err = first.Load(t.Context(), src, source.Origin{Key: "local"}, "Homogenic", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt)

	first.Wait()

	later, err := covers.New(covers.Options{Dir: dir, Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	none := fileSource{}

	img, err = later.Load(t.Context(), none, source.Origin{Key: "local"}, "Mezzanine", image.Point{})
	require.NoError(t, err, "the kept cover answers without the source")
	assert.Equal(t, image.Pt(600, 450), img.Bounds().Size())

	_, err = later.Load(t.Context(), src, source.Origin{Key: "local"}, "Homogenic", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt, "the album without a cover is remembered")

	_, err = later.Load(t.Context(), none, source.Origin{Key: "subsonic:3"}, "Mezzanine", image.Point{})
	require.ErrorIs(t, err, source.ErrNoArt, "another source's album of the same ref is its own")
}
