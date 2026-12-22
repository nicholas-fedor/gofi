// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/mp3-decoder"
)

// errDown is the failure of a connection that drops.
var errDown = errors.New("connection reset")

// mp3Fixtures lists the MP3 fixtures. The first is a variable-bitrate stereo file, and the second
// is a constant-bitrate mono one at 22.05 kHz.
var mp3Fixtures = []string{"vbr-art.mp3", "cbr-22k-mono.mp3"}

// TestMP3File covers a file giving exactly the samples, length, and format of package mp3's
// decoder, for reads of any size, at its end and after a seek.
func TestMP3File(t *testing.T) {
	t.Parallel()

	for _, name := range mp3Fixtures {
		for _, read := range []int{1, 333, 4096} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				data := readFixture(t, name)

				want, err := mp3.Open(t.Context(), bytes.NewReader(data))
				require.NoError(t, err)

				length, known := want.Len()
				require.True(t, known)

				got, format, err := decodeMP3(t.Context(), openFixture(t, name))
				require.NoError(t, err)
				t.Cleanup(func() { _ = got.Close() })

				info := want.Info()
				assert.Equal(t, beep.Format{SampleRate: beep.SampleRate(info.SampleRate), NumChannels: info.Channels, Precision: mp3Precision}, format)
				assert.Equal(t, int(length), got.Len())

				samples := drainAll(got, read)
				assert.True(t, slices.Equal(decoded(t, want), samples), "the samples differ from the decoder's")
				assert.Equal(t, got.Len(), got.Position())

				n, ok := got.Stream(make([][2]float64, 8))
				assert.Zero(t, n)
				assert.False(t, ok, "the stream has ended")
				require.NoError(t, got.Err())

				require.NoError(t, got.Seek(got.Len()/2))
				assert.Equal(t, got.Len()/2, got.Position())
				assert.True(t, slices.Equal(samples[got.Len()/2:], drainAll(got, read)), "the samples differ after a seek")
			})
		}
	}
}

// TestMP3Stream covers a source that cannot seek. It gives the samples of the file, knows no
// length, and refuses to seek.
func TestMP3Stream(t *testing.T) {
	t.Parallel()

	for _, name := range mp3Fixtures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file, _, err := decodeMP3(t.Context(), openFixture(t, name))
			require.NoError(t, err)
			t.Cleanup(func() { _ = file.Close() })

			stream, _, err := decodeMP3(t.Context(), streamOnly{Reader: bytes.NewReader(readFixture(t, name))})
			require.NoError(t, err)

			assert.Zero(t, stream.Len())
			assert.True(t, slices.Equal(drainAll(file, 4096), drainAll(stream, 4096)), "the samples differ from the file's")
			require.ErrorIs(t, stream.Seek(0), mp3.ErrNotSeekable)
		})
	}
}

// TestMP3Joined covers a stream joined partway through a frame, such as when tuning in to a
// station. It starts at the next whole frame and plays to the end.
func TestMP3Joined(t *testing.T) {
	t.Parallel()

	data := readFixture(t, "cbr-22k-mono.mp3")

	stream, format, err := decodeMP3(t.Context(), streamOnly{Reader: iotest.OneByteReader(bytes.NewReader(data[len(data)/3:]))})
	require.NoError(t, err)

	assert.Equal(t, 22050, int(format.SampleRate))
	assert.NotEmpty(t, drainAll(stream, 512))
	require.NoError(t, stream.Err())
}

// TestMP3Failures covers a file that is not MP3, seeks out of range, and a connection that drops
// before the first frame and during playback.
func TestMP3Failures(t *testing.T) {
	t.Parallel()

	_, _, err := decodeMP3(t.Context(), openFixture(t, "not-audio.mp3"))
	require.ErrorIs(t, err, mp3.ErrNoFrames)

	stream, _, err := decodeMP3(t.Context(), openFixture(t, "vbr-art.mp3"))
	require.NoError(t, err)

	defer stream.Close()

	require.ErrorIs(t, stream.Seek(-1), mp3.ErrOutOfRange)
	require.ErrorIs(t, stream.Seek(stream.Len()+1), mp3.ErrOutOfRange)

	_, _, err = decodeMP3(t.Context(), streamOnly{Reader: iotest.ErrReader(errDown)})
	require.ErrorIs(t, err, errDown)

	data := readFixture(t, "vbr-art.mp3")
	dropping := io.MultiReader(bytes.NewReader(data[:len(data)/2]), iotest.ErrReader(errDown))

	broken, _, err := decodeMP3(t.Context(), streamOnly{Reader: dropping})
	require.NoError(t, err)

	assert.NotEmpty(t, drainAll(broken, 4096))
	require.ErrorIs(t, broken.Err(), errDown)

	n, ok := broken.Stream(make([][2]float64, 8))
	assert.Zero(t, n)
	assert.False(t, ok, "the stream plays on after its failure")
}

// readFixture reads a fixture.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file's bytes.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "testdata", name))
	require.NoError(t, err)

	return data
}

// openFixture opens a fixture, which the stream that decodes it closes.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - *os.File: the open file.
func openFixture(t *testing.T, name string) *os.File {
	t.Helper()

	file, err := os.Open(filepath.Join("..", "testdata", name))
	require.NoError(t, err)

	return file
}

// decoded reads a decoder to its end.
//
// Parameters:
//   - t: the test.
//   - decoder: the decoder.
//
// Returns:
//   - [][2]float64: the frames.
func decoded(t *testing.T, decoder *mp3.Decoder) [][2]float64 {
	t.Helper()

	var out [][2]float64

	buffer := make([][2]float64, 4096)

	for {
		read, err := decoder.Read(buffer)
		out = append(out, buffer[:read]...)

		if errors.Is(err, io.EOF) {
			return out
		}

		require.NoError(t, err)
	}
}
