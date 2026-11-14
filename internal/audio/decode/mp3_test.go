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

	beepmp3 "github.com/gopxl/beep/v2/mp3"
	"github.com/hajimehoshi/go-mp3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// errDown is the failure of a connection that drops while the frames are looked for.
var errDown = errors.New("connection reset")

// layer1Header is an MPEG-1 layer I frame header, which go-mp3 refuses when it reads it first.
var layer1Header = []byte{0xFF, 0xFF, 0x90, 0x00}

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

				want, wantFormat, err := beepmp3.Decode(open())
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

// mp3Frames returns a fixture's MPEG frames, without the ID3v2 tag in front of them.
//
// Parameters:
//   - t: the test.
//   - name: the fixture.
//
// Returns:
//   - []byte: the frames.
func mp3Frames(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "testdata", name))
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(data, []byte(id3Magic)))

	// An ID3v2 tag's size is four bytes of seven bits each, after a 10-byte header.
	size := int(data[6])<<21 | int(data[7])<<14 | int(data[8])<<7 | int(data[9])

	return data[10+size:]
}

// TestSyncMP3JoinedMidFrame covers a station joined partway through a frame, behind bytes that
// look like a layer I header. The stream starts at the next whole frame and decodes, where go-mp3
// alone refuses it. The stream is read whole and a byte at a time.
func TestSyncMP3JoinedMidFrame(t *testing.T) {
	t.Parallel()

	frames := mp3Frames(t, "cbr-22k-mono.mp3")
	joined := append(slices.Clone(layer1Header), frames[37:]...)

	for name, wrap := range map[string]func(io.Reader) io.Reader{
		"whole":       func(r io.Reader) io.Reader { return r },
		"byte a time": iotest.OneByteReader,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synced, _, err := syncMP3(wrap(bytes.NewReader(joined)))
			require.NoError(t, err)

			rest, err := io.ReadAll(synced)
			require.NoError(t, err)
			assert.True(t, bytes.HasSuffix(frames, rest), "the stream continues from a frame of the file")
			assert.Less(t, len(frames)-len(rest), 1000, "it starts at the next frame, not much later")
		})
	}

	_, err := mp3.NewDecoder(bytes.NewReader(joined))
	require.Error(t, err, "go-mp3 alone stops at the layer I header")

	stream, format, err := decodeMP3(streamOnly{Reader: bytes.NewReader(joined)})
	require.NoError(t, err)
	assert.Equal(t, 22050, int(format.SampleRate))

	samples := make([][2]float64, 512)
	read, ok := stream.Stream(samples)
	assert.True(t, ok)
	assert.Positive(t, read)
	require.NoError(t, stream.Err())
}

// TestMP3JoinedSkipsMissingReservoir covers a stream joined partway through. Its first frames
// need audio data from frames before the join, which go-mp3 decodes from the wrong bytes, and
// the two granules after them inherit that in the decoder's state. So the stream starts after
// them: from its first sample to the end, it gives exactly the samples the whole file gives. It
// covers an MPEG-1 file, with two granules a frame, and an MPEG-2 file, with one. The fixtures'
// frames reach up to 500 bytes back, across several frames, and the stream drops no more than
// that reach and two granules more.
func TestMP3JoinedSkipsMissingReservoir(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"vbr-art.mp3", "cbr-22k-mono.mp3"} {
		for _, cut := range []int{300, 701} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				file, err := os.Open(filepath.Join("..", "testdata", name))
				require.NoError(t, err)

				whole, format, err := decodeMP3(file)
				require.NoError(t, err)
				t.Cleanup(func() { _ = whole.Close() })

				want := drainAll(whole, 4096)

				joined := mp3Frames(t, name)[cut:]

				stream, _, err := decodeMP3(streamOnly{Reader: bytes.NewReader(joined)})
				require.NoError(t, err)

				got := drainAll(stream, 4096)
				require.NoError(t, stream.Err())
				require.NotEmpty(t, got)
				assert.Equal(t, want[len(want)-len(got):], got, "the joined stream decodes as the whole file")

				at, first, ok := header.FindMPEGFrame(joined, nil)
				require.True(t, ok)

				count := 0

				for at < len(joined) {
					next, ok := header.ParseMPEGFrame(joined[at:])
					if !ok {
						break
					}

					at += next.Size
					count++
				}

				dropped := count - len(got)/first.Samples
				assert.Positive(t, dropped, "the frames that need earlier bytes are dropped")
				assert.LessOrEqual(t, dropped, 9, "%d Hz frames reach back at most 8 frames", format.SampleRate)
			})
		}
	}
}

// TestSyncMP3Unchanged covers the streams that come back as they are:
//   - one that starts at a frame.
//   - one that starts with an ID3v2 tag for go-mp3 to skip.
//   - one too short to hold two frames.
//   - one with no frame in its first window, whose bytes past the window still follow.
func TestSyncMP3Unchanged(t *testing.T) {
	t.Parallel()

	frames := mp3Frames(t, "cbr-22k-mono.mp3")
	tagged, err := os.ReadFile(filepath.Join("..", "testdata", "vbr-art.mp3"))
	require.NoError(t, err)

	noise := bytes.Repeat([]byte{0x01, 0x02, 0x03}, mp3SyncWindow)

	for name, data := range map[string][]byte{
		"at a frame": frames,
		"tagged":     tagged,
		"short":      frames[:10],
		"not mp3":    noise,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synced, skip, err := syncMP3(bytes.NewReader(data))
			require.NoError(t, err)
			assert.Zero(t, skip, "nothing is dropped from a stream's own start")

			got, err := io.ReadAll(synced)
			require.NoError(t, err)
			assert.Equal(t, data, got)
		})
	}
}

// TestSyncMP3ReadFailure covers a connection that drops while the first frame is looked for.
func TestSyncMP3ReadFailure(t *testing.T) {
	t.Parallel()

	_, _, err := syncMP3(iotest.ErrReader(errDown))
	require.ErrorIs(t, err, errDown)

	_, _, err = decodeMP3(streamOnly{Reader: iotest.ErrReader(errDown)})
	require.ErrorIs(t, err, errDown)
}
