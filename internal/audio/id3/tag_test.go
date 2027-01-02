// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"io"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
)

// stuckFile is a file that reads but cannot seek.
type stuckFile struct {
	*bytes.Reader
}

// Seek fails.
//
// Returns:
//   - int64: always 0.
//   - error: the failure.
func (stuckFile) Seek(int64, int) (int64, error) { return 0, errShare }

// TestTagHeaders covers the headers of tags with an extended header and of tags that cannot be read.
func TestTagHeaders(t *testing.T) {
	t.Parallel()

	title3, title4 := id3test.Frame(3, "TIT2", 0, "a"), id3test.Frame(4, "TIT2", 0, "a")

	tests := map[string]struct {
		file []byte
		want []string
	}{
		"v2.3 extended":           {file: id3test.Tag(3, flagExtended, []byte{0, 0, 0, 6}, make([]byte, 6), title3), want: []string{"TIT2:a"}},
		"v2.4 extended":           {file: id3test.Tag(4, flagExtended, []byte{0, 0, 0, 6, 1, 0}, title4), want: []string{"TIT2:a"}},
		"v2.3 extended too long":  {file: id3test.Tag(3, flagExtended, []byte{0xff, 0xff, 0xff, 0xff}, title3), want: nil},
		"v2.4 extended too short": {file: id3test.Tag(4, flagExtended, []byte{0, 0, 0, 3}, title4), want: nil},
		"v2.4 extended damaged":   {file: id3test.Tag(4, flagExtended, []byte{0, 0, 0, 0x80}, title4), want: nil},
		"extended cut":            {file: id3test.Tag(4, flagExtended, []byte{0, 0}), want: nil},
		"v2.2 compressed":         {file: id3test.Tag(2, flagCompressed2, id3test.Frame(2, "TT2", 0, "a")), want: nil},
		"unknown version":         {file: id3test.Tag(5, 0, title4), want: nil},
		"first version":           {file: id3test.Tag(1, 0, title4), want: nil},
		"size not syncsafe":       {file: slices.Concat([]byte("ID3\x03\x00\x00\x00\x00\x00\x8b"), title3), want: nil},
		"no tag":                  {file: []byte("not a tag at all"), want: nil},
		"short":                   {file: []byte("ID3"), want: nil},
		"empty":                   {file: nil, want: nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := read(bytes.NewReader(tt.file), every)
			require.NoError(t, err)
			assert.Equal(t, tt.want, found)
		})
	}
}

// TestUnsynchronised covers unsynchronised tags. Up to ID3v2.3, the whole tag is, and its frame sizes count
// the bytes from before. In ID3v2.4, each frame is by itself, by the tag's flag or its own.
func TestUnsynchronised(t *testing.T) {
	t.Parallel()

	want := []string{"PRIV:\xff\xfb\xff\x00\xff", "TIT2:a"}

	// The size of the first frame is that of its content before the zero bytes were put in.
	whole := slices.Concat([]byte("PRIV\x00\x00\x00\x05\x00\x00\xff\x00\xfb\xff\x00\x00\xff\x00"), id3test.Frame(3, "TIT2", 0, "a"))
	stored := "\xff\x00\xfb\xff\x00\x00\xff\x00"

	for name, file := range map[string][]byte{
		"v2.3":       id3test.Tag(3, flagUnsynced, whole),
		"v2.4":       id3test.Tag(4, flagUnsynced, id3test.Frame(4, "PRIV", 0, stored), id3test.Frame(4, "TIT2", 0, "a")),
		"v2.4 frame": id3test.Tag(4, 0, id3test.Frame(4, "PRIV", flagUnsynced4, stored), id3test.Frame(4, "TIT2", 0, "a")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := read(bytes.NewReader(file), every)
			require.NoError(t, err)
			assert.Equal(t, want, found)
		})
	}

	require.NoError(t, iotest.TestReader(
		&unsynchronised{src: iotest.OneByteReader(bytes.NewReader([]byte(stored))), marked: false}, []byte("\xff\xfb\xff\x00\xff"),
	))
}

// TestSkipFails covers a large frame to pass over in a file that cannot seek after all, and one that the
// file ends in.
func TestSkipFails(t *testing.T) {
	t.Parallel()

	file := id3test.Tag(3, 0, id3test.Frame(3, "APIC", 0, string(make([]byte, 3*bufferSize))), id3test.Frame(3, "TIT2", 0, "a"))

	_, err := read(stuckFile{Reader: bytes.NewReader(file)}, only("TIT2"))
	require.ErrorIs(t, err, errShare)

	found, err := read(bytes.NewReader(file[:2*bufferSize]), only("TIT2"))
	require.NoError(t, err)
	assert.Empty(t, found)

	found, err = read(io.LimitReader(bytes.NewReader(file), 2*bufferSize), only("TIT2"))
	require.NoError(t, err)
	assert.Empty(t, found)
}
