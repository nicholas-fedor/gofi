// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// headBytes is how much of a fixture's start the tests read the index from, as much as the YouTube
// source reads.
const headBytes = 64 << 10

// TestReadWebM covers a WebM file whose Cues come first:
//   - the points are its cue points.
//   - the file has no Cues left to read.
//   - the header is the one its index makes.
func TestReadWebM(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")

	index, ok := readIndex(data[:headBytes])
	require.True(t, ok)

	webm, ok := parseWebM(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, webm.cues, index.points)
	assert.Equal(t, int64(-1), index.cuesStart())
	assert.Equal(t, webm.header(data), index.headerOf(data))
}

// TestReadMP4 covers a fragmented MP4 file:
//   - the points are its fragments.
//   - the file has no Cues to read.
//   - the header is a copy of the boxes up to the end of the moov box.
func TestReadMP4(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.m4a")

	index, ok := readIndex(data[:headBytes])
	require.True(t, ok)

	mp4, ok := parseMP4(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, mp4.frags, index.points)
	assert.Equal(t, int64(-1), index.cuesStart())

	header := index.headerOf(data)
	assert.True(t, bytes.Equal(data[:mp4.header], header))

	header[0]++
	assert.NotEqual(t, data[0], header[0], "the header is a copy")

	index.addCues(data)
	assert.Equal(t, mp4.frags, index.points, "an MP4 file has no Cues to read")
}

// TestReadCuesLast covers a WebM file whose Cues follow its Clusters, so its start has no points.
// The index says where the Cues lie, and each point read from there is the start of a Cluster.
// Bytes where no Cues start leave the points empty.
func TestReadCuesLast(t *testing.T) {
	t.Parallel()

	data := fixture(t, "cues-end.webm")

	index, ok := readIndex(data[:4096])
	require.True(t, ok)
	assert.Empty(t, index.points)

	at := index.cuesStart()
	require.Positive(t, at)

	index.addCues(data[:16])
	assert.Empty(t, index.points, "no Cues start there")

	index.addCues(data[at:])
	require.NotEmpty(t, index.points)

	cluster, found := readElement(data, int(index.points[len(index.points)-1].Pos))
	require.True(t, found)
	assert.Equal(t, idCluster, cluster.id)
	assert.Equal(t, int64(-1), index.cuesStart(), "the points are read")
}

// TestReadRefuses covers bytes that are neither a WebM nor a fragmented MP4 file.
func TestReadRefuses(t *testing.T) {
	t.Parallel()

	_, ok := readIndex([]byte("neither a WebM nor an MP4 file"))
	assert.False(t, ok)
}

// TestFindIndexed covers planning a WebM or fragmented MP4 file by its index:
//   - the last point at or before the offset, after the file's header.
//   - the first Cluster for the track's start.
//   - Cues that lie past a short head, fetched on their own.
func TestFindIndexed(t *testing.T) {
	t.Parallel()

	webm := fixture(t, "dash.webm")

	cut, err := Find(t.Context(), &fakeFile{contentType: "audio/webm", data: webm}, 22*time.Second)
	require.NoError(t, err)
	assert.Equal(t, audio.CodecWebM, cut.Codec)
	assert.Positive(t, cut.First)
	assert.Positive(t, cut.Start)
	assert.LessOrEqual(t, cut.Start, 22*time.Second)

	shaped, err := cut.Splice(bytes.NewReader(webm[cut.First:]))
	require.NoError(t, err)

	got, err := io.ReadAll(shaped)
	require.NoError(t, err)
	assert.Greater(t, len(got), len(webm)-int(cut.First), "the header goes in front")

	cut, err = Find(t.Context(), &fakeFile{contentType: "audio/mp4", data: fixture(t, "dash.m4a")}, 30*time.Second)
	require.NoError(t, err)
	assert.Equal(t, audio.CodecM4A, cut.Codec)
	assert.Positive(t, cut.First)

	cut, err = Find(t.Context(), &fakeFile{contentType: "audio/webm", data: webm}, 0)
	require.NoError(t, err)
	assert.Zero(t, cut.Start, "the first Cluster starts the track")

	last := fixture(t, "cues-end.webm")
	served := &fakeFile{contentType: "audio/webm", data: last}
	remote := &file{fetcher: served, contentType: "audio/webm", head: last[:4096], size: int64(len(last)), fetches: maxFetches}

	cut, ok := remote.indexed(t.Context(), 12*time.Second)
	require.True(t, ok)
	assert.Positive(t, cut.First, "the Cues past the head are fetched")
	assert.Len(t, served.requests(), 1)
}

// TestFindInsideFile covers an index whose last points lie past the end of the file, as in a file
// whose server sends less than its index lists. The plan starts at the last point inside the file,
// not at a range the server refuses.
func TestFindInsideFile(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.m4a")

	index, ok := parseMP4(data[:headBytes])
	require.True(t, ok)
	require.Greater(t, len(index.frags), 3)

	kept := index.frags[len(index.frags)/2]
	short := data[:kept.Pos+1]

	cut, err := Find(t.Context(), &fakeFile{contentType: "audio/mp4", data: short}, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, kept.Pos, cut.First)
	assert.Equal(t, kept.At, cut.Start)

	_, err = Open(t.Context(), &fakeFile{contentType: "audio/mp4", data: short}, time.Hour)
	require.NoError(t, err, "the range the plan asks for is one the server sends")
}

// TestStartAt covers which point a range starts at.
//
// It is the last one at or before the offset that lies inside the file, with the file's size known
// or unknown. A range never starts at a point inside the file's header. Such a point is not the
// start of a Cluster or fragment.
func TestStartAt(t *testing.T) {
	t.Parallel()

	points := []cuePoint{
		{At: 0, Pos: 100},
		{At: time.Second, Pos: -1},
		{At: 2 * time.Second, Pos: 300},
		{At: 3 * time.Second, Pos: 500},
	}

	tests := []struct {
		name   string
		header int
		offset time.Duration
		size   int64
		want   cuePoint
	}{
		{name: "inside the file", offset: 3 * time.Second, size: 1000, want: cuePoint{At: 3 * time.Second, Pos: 500}},
		{name: "past the end", offset: 3 * time.Second, size: 500, want: cuePoint{At: 2 * time.Second, Pos: 300}},
		{name: "unknown size", offset: 3 * time.Second, size: -1, want: cuePoint{At: 3 * time.Second, Pos: 500}},
		{name: "negative position", offset: time.Second, size: 1000, want: cuePoint{At: 0, Pos: 100}},
		{name: "none inside", offset: 3 * time.Second, size: 100, want: cuePoint{At: 0, Pos: 0}},
		{name: "at the header's end", header: 300, offset: 2 * time.Second, size: 1000, want: points[2]},
		{name: "inside the header", header: 400, offset: 2 * time.Second, size: 1000, want: cuePoint{At: 0, Pos: 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			index := cueIndex{webm: nil, points: points, header: tt.header}
			assert.Equal(t, tt.want, index.startAt(tt.offset, tt.size))
		})
	}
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
