// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gopxl/beep/v2/mp3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMP3MatchesBeep covers the MP3 stream giving exactly the frames, format and length beep's
// decoder gives. It covers reads of any size, a seek and the end of the stream.
func TestMP3MatchesBeep(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"vbr-art.mp3", "cbr-22k-mono.mp3"} {
		for _, read := range []int{1, 333, 4096} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				open := func() *os.File {
					file, err := os.Open(filepath.Join("..", "testdata", name))
					require.NoError(t, err)

					return file
				}

				want, wantFormat, err := mp3.Decode(open())
				require.NoError(t, err)
				t.Cleanup(func() { _ = want.Close() })

				got, gotFormat, err := decodeMP3(open())
				require.NoError(t, err)
				t.Cleanup(func() { _ = got.Close() })

				assert.Equal(t, wantFormat, gotFormat)
				assert.Equal(t, want.Len(), got.Len())
				assert.Equal(t, drainAll(want, read), drainAll(got, read))
				assert.Equal(t, want.Position(), got.Position())

				n, ok := got.Stream(make([][2]float64, 8))
				assert.Zero(t, n)
				assert.False(t, ok, "the stream has ended")
				require.NoError(t, got.Err())

				require.NoError(t, want.Seek(want.Len()/2))
				require.NoError(t, got.Seek(got.Len()/2))
				assert.Equal(t, drainAll(want, read), drainAll(got, read), "after a seek")
			})
		}
	}
}

// TestMP3Failures covers a file that is not MP3 and seeks out of range.
func TestMP3Failures(t *testing.T) {
	t.Parallel()

	file, err := os.Open(filepath.Join("..", "testdata", "not-audio.mp3"))
	require.NoError(t, err)

	defer file.Close()

	_, _, err = decodeMP3(file)
	require.ErrorContains(t, err, "mp3: ")

	good, err := os.Open(filepath.Join("..", "testdata", "vbr-art.mp3"))
	require.NoError(t, err)

	stream, _, err := decodeMP3(good)
	require.NoError(t, err)

	defer stream.Close()

	require.ErrorContains(t, stream.Seek(-1), "out of range")
	require.ErrorContains(t, stream.Seek(stream.Len()+1), "out of range")
}
