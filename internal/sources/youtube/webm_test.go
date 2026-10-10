// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseWebMCuesFirst covers a WebM file laid out as YouTube's: its Cues come before its
// Clusters, each cue point names the start of a Cluster, the times rise from 0, and the header
// ends at the first Cluster with the Segment's size marked unknown.
func TestParseWebMCuesFirst(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.webm")

	index, ok := parseWebM(data[:headBytes])
	require.True(t, ok)

	assert.Equal(t, 1_000_000, index.scale)
	require.Greater(t, len(index.cues), 5)
	assert.Equal(t, time.Duration(0), index.cues[0].at)

	for i, cue := range index.cues {
		cluster, found := readElement(data, int(cue.pos))
		require.True(t, found)
		assert.Equal(t, idCluster, cluster.id, "cue %d names a Cluster", i)

		if i > 0 {
			assert.Greater(t, cue.at, index.cues[i-1].at)
		}
	}

	header := index.header(data)
	assert.Len(t, header, index.cluster)
	assert.Equal(t, unknownSize, header[index.sizeAt:index.sizeAt+len(unknownSize)])
	assert.True(t, bytes.Equal(data[:index.sizeAt], header[:index.sizeAt]))
	assert.NotEqual(t, data[index.sizeAt:index.sizeAt+8], header[index.sizeAt:index.sizeAt+8], "the copy changed")
}

// TestParseWebMCuesLast covers a WebM file whose Cues follow its Clusters: the head holds no
// cue points but the SeekHead says where they lie, and they read from there.
func TestParseWebMCuesLast(t *testing.T) {
	t.Parallel()

	data := fixture(t, "cues-end.webm")

	index, ok := parseWebM(data[:4096])
	require.True(t, ok)
	assert.Empty(t, index.cues)
	require.Positive(t, index.cuesAt)

	cues := cuesAt(data[index.segment+index.cuesAt:], index.segment, index.scale)
	require.NotEmpty(t, cues)

	cluster, found := readElement(data, int(cues[len(cues)-1].pos))
	require.True(t, found)
	assert.Equal(t, idCluster, cluster.id)

	assert.Nil(t, cuesAt(data[:16], index.segment, index.scale), "no Cues start there")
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
