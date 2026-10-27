// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cues

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// headBytes is how much of a fixture's start the tests read the index from, as much as the
// YouTube source reads.
const headBytes = 64 << 10

// TestReadWebM covers a WebM file whose Cues come first: the points are its cue points, there
// are no Cues to read later, and the header is the one its index makes.
func TestReadWebM(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")

	index, ok := Read(data[:headBytes])
	require.True(t, ok)

	webm, ok := parseWebM(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, webm.cues, index.Points)
	assert.Equal(t, int64(-1), index.CuesAt())
	assert.Equal(t, webm.header(data), index.Header(data))
}

// TestReadMP4 covers a fragmented MP4 file: the points are its fragments, there are no Cues to
// read, and the header is a copy of the boxes up to the end of the moov box.
func TestReadMP4(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.m4a")

	index, ok := Read(data[:headBytes])
	require.True(t, ok)

	mp4, ok := parseMP4(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, mp4.frags, index.Points)
	assert.Equal(t, int64(-1), index.CuesAt())

	header := index.Header(data)
	assert.True(t, bytes.Equal(data[:mp4.header], header))

	header[0]++
	assert.NotEqual(t, data[0], header[0], "the header is a copy")

	index.ReadCues(data)
	assert.Equal(t, mp4.frags, index.Points, "an MP4 file has no Cues to read")
}

// TestReadCuesLast covers a WebM file whose Cues follow its Clusters: its start holds no points,
// CuesAt says where the Cues lie, and ReadCues reads the points from there, each naming a
// Cluster. Bytes where no Cues start leave the points empty.
func TestReadCuesLast(t *testing.T) {
	t.Parallel()

	data := fixture(t, "cues-end.webm")

	index, ok := Read(data[:4096])
	require.True(t, ok)
	assert.Empty(t, index.Points)

	at := index.CuesAt()
	require.Positive(t, at)

	index.ReadCues(data[:16])
	assert.Empty(t, index.Points, "no Cues start there")

	index.ReadCues(data[at:])
	require.NotEmpty(t, index.Points)

	cluster, found := readElement(data, int(index.Points[len(index.Points)-1].Pos))
	require.True(t, found)
	assert.Equal(t, idCluster, cluster.id)
	assert.Equal(t, int64(-1), index.CuesAt(), "the points are read")
}

// TestReadRefuses covers bytes that are neither a WebM nor a fragmented MP4 file.
func TestReadRefuses(t *testing.T) {
	t.Parallel()

	_, ok := Read([]byte("neither a WebM nor an MP4 file"))
	assert.False(t, ok)
}

// fixture reads a file of testdata.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return data
}
