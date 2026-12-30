// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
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

// recoveringFile is a file whose reads fail once at an offset, as when a share is away for a moment.
type recoveringFile struct {
	failingFile

	// failed reports whether a read has failed.
	failed bool
}

// Read reads up to the offset, fails there once, and then reads on.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: the failure.
func (f *recoveringFile) Read(buf []byte) (int, error) {
	if f.failed {
		return f.Reader.Read(buf)
	}

	read, err := f.failingFile.Read(buf)
	f.failed = err != nil

	return read, err
}

// readTagged returns a file of the art fixtures' Embedded album, which has tags with a picture.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func readTagged(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "testdata", "art", "Embedded", name))
	require.NoError(t, err)

	return data
}

// TestReadAnyOffset covers a file at an offset other than its start. Its tags and its cover read all the
// same.
func TestReadAnyOffset(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"01 Picture.flac", "02 Picture.mp3"} {
		file := bytes.NewReader(readTagged(t, name))

		_, err := file.Seek(100, io.SeekStart)
		require.NoError(t, err)

		cover, err := Cover(file)
		require.NoError(t, err)
		assert.NotEmpty(t, cover.Data, name)
		assert.Contains(t, cover.MediaType, "image/", name)
	}

	for _, name := range []string{"track.flac", "track.mp3"} {
		file, err := os.Open(filepath.Join("..", "scan", "testdata", "gain", name))
		require.NoError(t, err)

		t.Cleanup(func() { _ = file.Close() })

		_, err = file.Seek(100, io.SeekStart)
		require.NoError(t, err)

		found, err := Read(file)
		require.NoError(t, err)
		assert.Equal(t, gainTagged, found.Gain, name)
	}
}

// TestReadUnreadable covers a file whose reads fail at its start, in its headers, and in its
// picture. The cover fails with the read's failure, and so do the tags up to the picture. A file cut
// short at the same places has no tags or cover to give and is no failure.
func TestReadUnreadable(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"01 Picture.flac", "02 Picture.mp3"} {
		data := readTagged(t, name)

		for _, from := range []int64{0, 6, 40, 200} {
			require.Less(t, from, int64(len(data)))

			_, err := Cover(failingFile{Reader: bytes.NewReader(data), from: from})
			require.ErrorIs(t, err, errShare, "%s from %d", name, from)

			if from < 200 {
				_, err = Read(failingFile{Reader: bytes.NewReader(data), from: from})
				require.ErrorIs(t, err, errShare, "%s from %d", name, from)
			}

			cover, err := Cover(bytes.NewReader(data[:from]))
			require.NoError(t, err, "%s cut at %d", name, from)
			assert.Equal(t, Picture{}, cover, "%s cut at %d", name, from)

			_, err = Read(bytes.NewReader(data[:from]))
			require.NoError(t, err, "%s cut at %d", name, from)
		}
	}
}

// TestReadUncheckedPicture covers an Ogg file whose read fails once while its picture is checked. The tag
// library allocates what a picture declares, so it reads nothing of a file whose check did not finish.
func TestReadUncheckedPicture(t *testing.T) {
	t.Parallel()

	comments := append([]byte("\x03vorbis"), flactest.VorbisComment("TITLE="+strings.Repeat("x", 1000)).Body...)
	data := oggOf(comments, 1)
	from := int64(len(data) - 1)
	file := &recoveringFile{Reader: bytes.NewReader(data), from: from, failed: false}

	_, err := Read(file)
	require.ErrorIs(t, err, errShare)
	assert.Equal(t, 1, file.Len(), "the file stays where its read failed")
}

// TestReadUnseekable covers a file without a tag at its start, whose tag is looked for at its end. A share
// that is away fails the seek there, and the tags and the cover fail with it. A file too short for such a
// tag fails the seek too, but only has no tags.
func TestReadUnseekable(t *testing.T) {
	t.Parallel()

	data := []byte("a file with no tag at all")
	away := unseekableEnd{Reader: bytes.NewReader(data)}

	_, err := Read(away)
	require.ErrorIs(t, err, errShare)

	_, err = Cover(away)
	require.ErrorIs(t, err, errShare)

	found, err := Read(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, Tags{}, found)

	cover, err := Cover(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, Picture{}, cover)
}

// TestLeadingNumber covers reading the number before an optional "/total" in track and disc
// tag values. It covers "n/total" forms, padding, negative numbers, and non-string values.
func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	// tests maps each raw tag value to the number read from it.
	tests := map[any]int{
		"3":       3,
		"3/11":    3,
		" 07 / 9": 7,
		"/11":     0,
		"x":       0,
		"-2":      0,
		5:         0,
		nil:       0,
	}

	for raw, want := range tests {
		assert.Equal(t, want, leadingNumber(raw), "%v", raw)
	}
}
