// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
)

// errShare is the failure of a read on a network share that is away.
var errShare = errors.New("stale file handle")

// every asks for each frame of any size.
//
// Returns:
//   - int64: the largest size there is.
func every(string) int64 { return math.MaxInt64 }

// only asks for the frames with one ID, of any size.
//
// Parameters:
//   - wanted: the ID.
//
// Returns:
//   - func(string) int64: gives the limit of a frame.
func only(wanted string) func(string) int64 {
	return func(id string) int64 {
		if id == wanted {
			return math.MaxInt64
		}

		return 0
	}
}

// read collects the frames of a file.
//
// Parameters:
//   - src: the file.
//   - limit: gives the size above which a frame is left out.
//
// Returns:
//   - []string: each frame's ID and content, with a colon between them.
//   - error: the read failure.
func read(src io.Reader, limit func(string) int64) ([]string, error) {
	var found []string

	for frame, err := range Frames(src, limit) {
		if err != nil {
			return found, err
		}

		found = append(found, frame.ID+":"+string(frame.body))
	}

	return found, nil
}

// TestFrames covers the frames of each version, their flags, and where a damaged tag ends.
func TestFrames(t *testing.T) {
	t.Parallel()

	first := []string{"TIT2:a"}
	plain := strings.Repeat("c", 0x84)

	tests := map[string]struct {
		file []byte
		want []string
	}{
		"v2.2":                    {file: id3test.Tag(2, 0, id3test.Frame(2, "TT2", 0, "a"), id3test.Frame(2, "COM", 0, "b")), want: []string{"TIT2:a", "COM:b"}},
		"v2.3":                    {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), id3test.Frame(3, "TPE1", 0, "b")), want: []string{"TIT2:a", "TPE1:b"}},
		"v2.4":                    {file: id3test.Tag(4, 0, id3test.Frame(4, "TIT2", 0, "a")), want: first},
		"v2.3 grouped":            {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0x20, "ga")), want: first},
		"v2.4 grouped":            {file: id3test.Tag(4, 0, id3test.Frame(4, "TIT2", 0x40, "ga")), want: first},
		"v2.4 with length":        {file: id3test.Tag(4, 0, id3test.Frame(4, "TIT2", 0x01, "\x00\x00\x00\x01a")), want: first},
		"v2.3 compressed":         {file: id3test.Tag(3, 0, id3test.Frame(3, "TPE1", 0x80, "z"), id3test.Frame(3, "TIT2", 0, "a")), want: first},
		"v2.3 encrypted":          {file: id3test.Tag(3, 0, id3test.Frame(3, "TPE1", 0x40, "z"), id3test.Frame(3, "TIT2", 0, "a")), want: first},
		"v2.4 compressed":         {file: id3test.Tag(4, 0, id3test.Frame(4, "TPE1", 0x08, "z"), id3test.Frame(4, "TIT2", 0, "a")), want: first},
		"v2.4 encrypted":          {file: id3test.Tag(4, 0, id3test.Frame(4, "TPE1", 0x04, "z"), id3test.Frame(4, "TIT2", 0, "a")), want: first},
		"empty frame":             {file: id3test.Tag(3, 0, id3test.Frame(3, "TPE1", 0, ""), id3test.Frame(3, "TIT2", 0, "a")), want: first},
		"padding":                 {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), make([]byte, 100)), want: first},
		"short padding":           {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), make([]byte, 3)), want: first},
		"size past the tag":       {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), []byte("TPE1\xff\xff\xff\xff\x00\x00b")), want: first},
		"size past the tag, v2.4": {file: id3test.Tag(4, 0, id3test.Frame(4, "TIT2", 0, "a"), []byte("TPE1\x00\x00\x00\x80\x00\x00b")), want: first},
		"v2.2 odd ID":             {file: id3test.Tag(2, 0, id3test.Frame(2, "t2 ", 0, "b"), id3test.Frame(2, "TT2", 0, "a")), want: []string{"t2 :b", "TIT2:a"}},
		"v2.3 short ID":           {file: id3test.Tag(3, 0, id3test.Frame(3, "TS2\x00", 0, "b"), id3test.Frame(3, "TIT2", 0, "a")), want: []string{"TS2\x00:b", "TIT2:a"}},
		"v2.4 plain size": {
			file: id3test.Tag(4, 0, []byte("COMM\x00\x00\x00\x84\x00\x00"+plain), id3test.Frame(4, "TIT2", 0, "a")),
			want: []string{"COMM:" + plain, "TIT2:a"},
		},
		"cut frame":     {file: id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), id3test.Frame(3, "TPE1", 0, "bcd"))[:33], want: first},
		"after the tag": {file: append(id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a")), id3test.Frame(3, "TPE1", 0, "b")...), want: first},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := read(bytes.NewReader(tt.file), every)
			require.NoError(t, err)
			assert.Equal(t, tt.want, found)

			found, err = read(iotest.OneByteReader(bytes.NewReader(tt.file)), every)
			require.NoError(t, err)
			assert.Equal(t, tt.want, found, "from a file that cannot seek")
		})
	}
}

// TestFramesWanted covers the frames that are not asked for, and those above their limit. The frames after
// them are read all the same. A file that can seek is not read inside them.
func TestFramesWanted(t *testing.T) {
	t.Parallel()

	large := string(make([]byte, 300_000))
	file := id3test.Tag(3, 0, id3test.Frame(3, "APIC", 0, large), id3test.Frame(3, "TIT2", 0, "a"))

	src := &countingFile{Reader: bytes.NewReader(file), read: 0}

	found, err := read(src, func(string) int64 { return int64(len(large)) - 1 })
	require.NoError(t, err)
	assert.Equal(t, []string{"TIT2:a"}, found)
	assert.Less(t, src.read, 5*bufferSize)

	found, err = read(bytes.NewReader(file), only("APIC"))
	require.NoError(t, err)
	assert.Equal(t, []string{"APIC:" + large}, found)
}

// countingFile is a file that counts the bytes read of it.
type countingFile struct {
	*bytes.Reader

	// read is how many bytes were read.
	read int
}

// Read reads and counts.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the end.
func (f *countingFile) Read(buf []byte) (int, error) {
	count, err := f.Reader.Read(buf)
	f.read += count

	return count, err
}

// TestFramesStopped covers a caller that takes the first frame alone.
func TestFramesStopped(t *testing.T) {
	t.Parallel()

	count := 0

	for range Frames(bytes.NewReader(id3test.Tag(3, 0, id3test.Frame(3, "TIT2", 0, "a"), id3test.Frame(3, "TPE1", 0, "b"))), every) {
		count++

		break
	}

	assert.Equal(t, 1, count)
}

// TestFramesUnreadable covers a read that fails at every offset of a tag. The frames before the failure are
// yielded, and the failure comes last.
func TestFramesUnreadable(t *testing.T) {
	t.Parallel()

	file := id3test.Tag(3, flagExtended, []byte{0, 0, 0, 2, 0, 0}, id3test.Frame(3, "TIT2", 0, "a"), id3test.Frame(3, "APIC", 0, "picture"))

	for cut := range file {
		t.Run(fmt.Sprintf("at %d", cut), func(t *testing.T) {
			t.Parallel()

			_, err := read(io.MultiReader(bytes.NewReader(file[:cut]), iotest.ErrReader(errShare)), every)
			require.ErrorIs(t, err, errShare)
		})
	}
}

// TestFramesRepeated covers a tag of 200,000 tiny frames with one ID, which reads in time that grows with its
// size alone.
func TestFramesRepeated(t *testing.T) {
	t.Parallel()

	file := id3test.Tag(3, 0, bytes.Repeat(id3test.Frame(3, "TIT2", 0, "\x00"), 200_000))
	start := time.Now()

	found, err := read(bytes.NewReader(file), every)
	require.NoError(t, err)
	assert.Len(t, found, 200_000)
	assert.Less(t, time.Since(start), 10*time.Second)
}
