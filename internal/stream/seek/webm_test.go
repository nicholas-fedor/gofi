// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseWebMCuesFirst covers a WebM file laid out as YouTube's:
//   - its Cues come before its Clusters.
//   - each cue point names the start of a Cluster.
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
