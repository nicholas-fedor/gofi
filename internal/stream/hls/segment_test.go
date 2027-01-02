// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
)

// errBroken is what a broken segment fails with.
var errBroken = errors.New("connection reset")

// TestSniff covers telling a segment's format from its first bytes.
func TestSniff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// head is the segment's start.
		head []byte
		// want is the format.
		want container
		// err is the error expected.
		err error
	}{
		{name: "ts", head: tsPackets(1), want: containerTS, err: nil},
		{name: "adts", head: adtsFrames(1), want: containerADTS, err: nil},
		{name: "mp3", head: silentFrames(1), want: containerMP3, err: nil},
		{name: "fmp4", head: []byte("\x00\x00\x00\x18ftypiso6"), want: 0, err: errFragmentedMP4},
		{name: "moof", head: []byte("\x00\x00\x00\x18moof"), want: 0, err: errFragmentedMP4},
		{name: "unknown", head: []byte("OggS\x00\x02\x00\x00"), want: 0, err: errUnknownSegment},
		{name: "reserved layer", head: []byte{0xff, 0xe0}, want: 0, err: errUnknownSegment},
		{name: "empty", head: nil, want: 0, err: errUnknownSegment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := sniff(tt.head)
			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestReadID3 covers reading the tag a segment starts with:
//   - a tag is read whole and the audio follows.
//   - a segment without one is left alone.
//   - one too short for a tag has none.
//   - a tag over the limit is skipped unread.
func TestReadID3(t *testing.T) {
	t.Parallel()

	tag := id3v24(textFrame("TIT2", "Kerala"))
	audio := silentFrames(2)

	reader := bufio.NewReaderSize(bytes.NewReader(append(append([]byte(nil), tag...), audio...)), peekSize)

	got, err := readID3(reader)
	require.NoError(t, err)
	assert.Equal(t, tag, got)

	rest, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, audio, rest)

	got, err = readID3(bufio.NewReader(bytes.NewReader(audio)))
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = readID3(bufio.NewReader(bytes.NewReader([]byte("ID3"))))
	require.NoError(t, err)
	assert.Nil(t, got)

	huge := id3test.Tag(4, 0, make([]byte, maxID3+1))
	reader = bufio.NewReaderSize(bytes.NewReader(append(huge, audio...)), peekSize)

	got, err = readID3(reader)
	require.NoError(t, err)
	assert.Nil(t, got)

	rest, err = io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, audio, rest, "the audio after a skipped tag")
}

// TestReadID3Fails covers a segment whose connection breaks in its tag.
func TestReadID3Fails(t *testing.T) {
	t.Parallel()

	tag := id3v24(textFrame("TIT2", "Kerala"))

	_, err := readID3(bufio.NewReader(iotest.ErrReader(errBroken)))
	require.ErrorIs(t, err, errBroken)

	_, err = readID3(bufio.NewReaderSize(io.MultiReader(bytes.NewReader(tag[:12]), iotest.ErrReader(errBroken)), 16))
	require.ErrorIs(t, err, errBroken)

	huge := id3test.Tag(4, 0, make([]byte, maxID3+1))

	_, err = readID3(bufio.NewReaderSize(io.MultiReader(bytes.NewReader(huge[:20]), iotest.ErrReader(errBroken)), 16))
	require.ErrorIs(t, err, errBroken)
}

// TestExtinfTitle covers the titles of EXTINF tags, as plain text and as attributes.
func TestExtinfTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Bonobo - Kerala", extinfTitle("Bonobo - Kerala"))
	assert.Equal(t, "Bonobo - Kerala", extinfTitle(`title="Kerala",artist="Bonobo"`))
	assert.Equal(t, "Kerala", extinfTitle(`title="Kerala"`))
	assert.Empty(t, extinfTitle(`title="",artist="Bonobo"`))
	assert.Empty(t, extinfTitle(""))
	assert.Equal(t, "first", firstOf("first", "second"))
	assert.Equal(t, "second", firstOf("", "second"))
}

// TestSegmentDeadline covers how long a segment may take to arrive:
//   - at least 30 seconds for short segments.
//   - four target durations for longer ones.
//   - never past 2 minutes, whatever target a playlist claims.
func TestSegmentDeadline(t *testing.T) {
	t.Parallel()

	for target, want := range map[time.Duration]time.Duration{
		2 * time.Second:  segmentFloor,
		20 * time.Second: 80 * time.Second,
		24 * time.Hour:   segmentCeiling,
	} {
		assert.Equal(t, want, segmentDeadline(target), "target %s", target)
	}
}
