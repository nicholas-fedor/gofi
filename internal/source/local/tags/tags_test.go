// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
)

// cancelingFile is a file that cancels its reader's context at a seek.
type cancelingFile struct {
	*bytes.Reader

	// cancel ends the reader's context.
	cancel context.CancelFunc
	// left is how many seeks come before the one that cancels.
	left int
}

// Seek moves, and cancels when no seeks are left.
//
// Parameters:
//   - offset: how far to move.
//   - whence: where to move from.
//
// Returns:
//   - int64: the new offset.
//   - error: the failure.
func (f *cancelingFile) Seek(offset int64, whence int) (int64, error) {
	if f.left == 0 {
		f.cancel()
	}

	f.left--

	return f.Reader.Seek(offset, whence)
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
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file := bytes.NewReader(readTagged(t, name))

			_, err := file.Seek(100, io.SeekStart)
			require.NoError(t, err)

			cover, err := Cover(t.Context(), file)
			require.NoError(t, err)
			assert.NotEmpty(t, cover.Data)
			assert.Contains(t, cover.MediaType, "image/")
		})
	}

	for _, name := range []string{"track.flac", "track.mp3"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file, err := os.Open(filepath.Join("..", "scan", "testdata", "gain", name))
			require.NoError(t, err)

			defer func() { _ = file.Close() }()

			_, err = file.Seek(100, io.SeekStart)
			require.NoError(t, err)

			found, err := Read(t.Context(), file)
			require.NoError(t, err)
			assert.Equal(t, gainTagged, found.Gain)
		})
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
			t.Run(fmt.Sprintf("%s at %d", name, from), func(t *testing.T) {
				t.Parallel()

				require.Less(t, from, int64(len(data)))

				_, err := Cover(t.Context(), failingFile{Reader: bytes.NewReader(data), from: from})
				require.ErrorIs(t, err, errShare)

				if from < 200 {
					_, err = Read(t.Context(), failingFile{Reader: bytes.NewReader(data), from: from})
					require.ErrorIs(t, err, errShare)
				}

				cover, err := Cover(t.Context(), bytes.NewReader(data[:from]))
				require.NoError(t, err)
				assert.Equal(t, Picture{}, cover)

				_, err = Read(t.Context(), bytes.NewReader(data[:from]))
				require.NoError(t, err)
			})
		}
	}
}

// TestReadCanceled covers a context that ends before the first read and one that ends during the reads. The
// tags and the cover fail with it.
func TestReadCanceled(t *testing.T) {
	t.Parallel()

	file := mp4Of(itemOf("\xa9nam", typeUTF8, "x"), itemOf(coverItem, typePNG, "y"))

	for seeks := range 3 {
		t.Run(fmt.Sprintf("after %d seeks", seeks), func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			_, err := Read(ctx, &cancelingFile{Reader: bytes.NewReader(file), cancel: cancel, left: seeks})
			require.ErrorIs(t, err, context.Canceled)

			ctx, cancel = context.WithCancel(t.Context())
			_, err = Cover(ctx, &cancelingFile{Reader: bytes.NewReader(file), cancel: cancel, left: seeks})
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

// TestDetect covers which reader each file goes to, by the tags that each gives. A FLAC file behind an ID3v2 tag
// has the tags of that tag. A file too short for a tag has none.
func TestDetect(t *testing.T) {
	t.Parallel()

	flac := flacOf(flactest.VorbisComment("TITLE=FLAC"))

	for want, file := range map[string][]byte{
		"FLAC":   flac,
		"Tone":   oggFLAC(t),
		"Vorbis": oggOf(append([]byte("\x03vorbis"), flactest.VorbisComment("TITLE=Vorbis").Body...), 1),
		"ID3":    append(id3Of([2]string{"TIT2", "\x00ID3"}), flac...),
		"MP4":    mp4Of(itemOf("\xa9nam", typeUTF8, "MP4")),
		"ID3v1":  append([]byte("audio in some other format"), id3v1Of("ID3v1")...),
		"":       flac[:3],
	} {
		t.Run(cmp.Or(want, "too short"), func(t *testing.T) {
			t.Parallel()

			found, err := Read(t.Context(), bytes.NewReader(file))
			require.NoError(t, err)
			assert.Equal(t, want, found.Title)
		})
	}
}
