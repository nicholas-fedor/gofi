// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseWebMCuesFirst covers a WebM file laid out as YouTube's:
//   - its Cues come before its Clusters.
//   - each cue point is at the start of a Cluster.
//   - the times rise from 0.
//   - the header ends at the first Cluster, with the Segment's size marked unknown.
func TestParseWebMCuesFirst(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")

	index, ok := parseWebM(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, 1_000_000, index.scale)
	require.Greater(t, len(index.cues), 5)
	assert.Equal(t, time.Duration(0), index.cues[0].At)

	for i, cue := range index.cues {
		cluster, found := readElement(data, int(cue.Pos))
		require.True(t, found)
		assert.Equal(t, idCluster, cluster.id, "cue %d names a Cluster", i)

		if i > 0 {
			assert.Greater(t, cue.At, index.cues[i-1].At)
		}
	}

	header := index.header(data)
	assert.Len(t, header, index.cluster)
	assert.Equal(t, unknownSize, header[index.sizeAt:index.sizeAt+len(unknownSize)])
	assert.True(t, bytes.Equal(data[:index.sizeAt], header[:index.sizeAt]))
	assert.NotEqual(t, data[index.sizeAt:index.sizeAt+8], header[index.sizeAt:index.sizeAt+8], "the copy changed")
}

// TestParseWebMScale covers the TimestampScale of RFC 9559, section 5.1.2.9, which counts the
// nanoseconds in one tick and may not be 0. A cue point lies 5 ticks in. An empty scale reads as
// its default of a millisecond, as RFC 8794, section 6.1, has an empty element read. A scale of 0,
// one too large for an int, and one whose cue time overflows a [time.Duration] leave no cue points.
// The file then opens from its start as one without Cues does.
func TestParseWebMScale(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scale []byte
		want  []cuePoint
	}{
		{name: "a microsecond", scale: []byte{0x03, 0xE8}, want: []cuePoint{{At: 5 * time.Microsecond, Pos: 60}}},
		{name: "empty", scale: nil, want: []cuePoint{{At: 5 * time.Millisecond, Pos: 60}}},
		{name: "zero", scale: []byte{0}, want: nil},
		{name: "past an int", scale: []byte{0x80, 0, 0, 0, 0, 0, 0, 0}, want: nil},
		{name: "overflowing the cue time", scale: []byte{0x40, 0, 0, 0, 0, 0, 0, 0}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			index, ok := parseWebM(webmWithScale(tt.scale))
			require.True(t, ok)
			assert.Equal(t, tt.want, index.cues)
		})
	}
}

// TestParseWebMRefuses covers bytes that are no WebM file, and a head that ends before the
// first Cluster.
func TestParseWebMRefuses(t *testing.T) {
	t.Parallel()

	_, ok := parseWebM([]byte("ftypisom, not a WebM file"))
	assert.False(t, ok)

	_, ok = parseWebM(fixture(t, "dash.m4a")[:4096])
	assert.False(t, ok)

	data := fixture(t, "dash.webm")

	index, ok := parseWebM(data)
	require.True(t, ok)

	_, ok = parseWebM(data[:index.cluster])
	assert.False(t, ok, "no Cluster in the head")
}

// webmWithScale builds the start of a WebM file whose Info has a TimestampScale and whose Cues
// have one cue point, 5 ticks in, at a Cluster 50 bytes into the Segment's data.
//
// Parameters:
//   - scale: the TimestampScale's data.
//
// Returns:
//   - []byte: the file's start, up to its first Cluster.
func webmWithScale(scale []byte) []byte {
	info := element(idInfo, element(idTimecodeScale, scale))
	position := element(idCueTrackPositions, element(idCueClusterPosition, []byte{50}))
	cues := element(idCues, element(idCuePoint, append(element(idCueTime, []byte{5}), position...)))
	segment := element(idSegment, slices.Concat(info, cues, element(idCluster, nil)))

	return append(element(idEBML, nil), segment...)
}

// element builds an EBML element of fewer than 127 bytes of data.
//
// Parameters:
//   - id: the element ID, with its length marker.
//   - data: its data.
//
// Returns:
//   - []byte: the element.
func element(id int, data []byte) []byte {
	out := make([]byte, 0, idLength(id)+1+len(data))

	for shift := (idLength(id) - 1) * byteBits; shift >= 0; shift -= byteBits {
		out = append(out, byte(id>>shift))
	}

	return append(append(out, topBit|byte(len(data))), data...)
}

// TestTickTime covers turning timestamp ticks into a time, up to the longest Duration.
func TestTickTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		ticks int
		scale int
		want  time.Duration
		fits  bool
	}{
		{name: "milliseconds", ticks: 1500, scale: 1_000_000, want: 1500 * time.Millisecond, fits: true},
		{name: "the longest Duration", ticks: math.MaxInt64, scale: 1, want: math.MaxInt64, fits: true},
		{name: "past the longest Duration", ticks: math.MaxInt64/1000 + 1, scale: 1000, want: 0, fits: false},
		{name: "an unreadable count", ticks: -1, scale: 1_000_000, want: 0, fits: false},
		{name: "no scale", ticks: 1500, scale: 0, want: 0, fits: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, fits := tickTime(tt.ticks, tt.scale)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.fits, fits)
		})
	}
}
