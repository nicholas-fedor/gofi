// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"errors"
	"io"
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

// unseekableEnd is a file that cannot seek from its end, as when a share is away and the file's size is
// unknown.
type unseekableEnd struct {
	*bytes.Reader
}

// Seek fails for an offset from the end.
//
// Parameters:
//   - offset: how far to move.
//   - whence: where to move from.
//
// Returns:
//   - int64: the new offset.
//   - error: the failure.
func (f unseekableEnd) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		return 0, errShare
	}

	return f.Reader.Seek(offset, whence)
}

// TestReadUnseekable covers a file without a tag at its start, whose tag is looked for at its end. A share
// that is away fails the seek there, and the tags fail with it. Such a tag has no room for a picture, and the
// cover does not look there. A file too short for the tag only has none.
func TestReadUnseekable(t *testing.T) {
	t.Parallel()

	data := []byte("a file with no tag at all")
	away := unseekableEnd{Reader: bytes.NewReader(data)}

	_, err := Read(t.Context(), away)
	require.ErrorIs(t, err, errShare)

	cover, err := Cover(t.Context(), away)
	require.NoError(t, err)
	assert.Equal(t, Picture{}, cover)

	found, err := Read(t.Context(), bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, Tags{}, found)
}

// TestReadAt covers a part inside a file, one that the file ends in, and one after its end. A file that fails
// is not touched again.
func TestReadAt(t *testing.T) {
	t.Parallel()

	src := &watchedFile{ReadSeeker: bytes.NewReader([]byte("0123456789")), ctx: t.Context(), err: nil}

	for offset, want := range map[int64]string{2: "2345", 8: "89", 10: "", 20: ""} {
		assert.Equal(t, want, string(src.readAt(offset, make([]byte, 4))), "%+v", offset)
	}

	require.NoError(t, src.err)

	src = &watchedFile{ReadSeeker: failingFile{Reader: bytes.NewReader([]byte("0123456789")), from: 3}, ctx: t.Context(), err: nil}

	assert.Equal(t, "2", string(src.readAt(2, make([]byte, 4))))
	require.ErrorIs(t, src.failure(), errShare)
	assert.Empty(t, src.readAt(0, make([]byte, 2)))
	assert.Zero(t, src.size())

	_, err := src.Read(make([]byte, 2))
	require.ErrorIs(t, err, errShare)
}
