// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errShare is the failure of a read on a network share that is away.
var errShare = errors.New("stale file handle")

// failingFile is a file whose reads fail from an offset on.
type failingFile struct {
	*bytes.Reader

	// from is the first offset that cannot be read.
	from int64
}

// Read reads up to the offset, where it fails.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: the failure.
func (f failingFile) Read(buf []byte) (int, error) {
	at := f.Size() - int64(f.Len())
	if at >= f.from {
		return 0, errShare
	}

	return f.Reader.Read(buf[:min(int64(len(buf)), f.from-at)])
}

// TestReadTags covers reading tags through the check. A file with cover art reads whole, from any
// offset. A FLAC file that declares a picture of 4 GiB is refused before the tag reader allocates
// it.
func TestReadTags(t *testing.T) {
	t.Parallel()

	file, err := os.Open(filepath.Join("..", "testdata", "art", "Embedded", "01 Picture.flac"))
	require.NoError(t, err)

	t.Cleanup(func() { _ = file.Close() })

	_, err = file.Seek(100, 0)
	require.NoError(t, err)

	meta, err := Read(file)
	require.NoError(t, err)
	require.NotNil(t, meta.Picture())
	assert.NotEmpty(t, meta.Picture().Data)

	huge := flacOf([2][]byte{{flacPicture}, pictureBlockOf(1<<32-1, []byte("\x89PNG"))})

	_, err = Read(bytes.NewReader(huge))
	require.ErrorIs(t, err, errPictureTooLong)
}

// TestReadUnreadable covers a file whose reads fail at its start, in its headers, and in its
// picture. Each fails with [ErrUnreadable] and the read's failure. A file cut short at the same
// places is malformed and not unreadable.
func TestReadUnreadable(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"01 Picture.flac", "02 Picture.mp3"} {
		data, err := os.ReadFile(filepath.Join("..", "testdata", "art", "Embedded", name))
		require.NoError(t, err)

		for _, from := range []int64{0, 6, 40, 200} {
			require.Less(t, from, int64(len(data)))

			_, err = Read(failingFile{Reader: bytes.NewReader(data), from: from})
			require.ErrorIs(t, err, ErrUnreadable, "%s from %d", name, from)
			require.ErrorIs(t, err, errShare, "%s from %d", name, from)

			_, err = Read(bytes.NewReader(data[:from]))
			require.NotErrorIs(t, err, ErrUnreadable, "%s cut at %d", name, from)
		}
	}
}
