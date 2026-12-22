// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"encoding/binary"
	"io"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rampSource fills each frame with its running index, left positive and right negative.
type rampSource struct {
	next float64
}

// Stream fills the frames with the next values of the ramp.
//
// Parameters:
//   - dst: the frames to fill.
func (r *rampSource) Stream(dst [][2]float64) {
	for i := range dst {
		dst[i] = [2]float64{r.next, -r.next}
		r.next++
	}
}

// TestPCMReaderRead covers that Read writes whole float32 frames only, in little-endian order and
// with the source's values.
func TestPCMReaderRead(t *testing.T) {
	t.Parallel()

	// tests lists buffer sizes and the bytes Read fills for each.
	tests := []struct {
		name      string
		size      int
		wantBytes int
	}{
		{name: "whole frames", size: 4 * bytesPerFrame, wantBytes: 4 * bytesPerFrame},
		{
			name:      "partial frame is not written",
			size:      2*bytesPerFrame + 3,
			wantBytes: 2 * bytesPerFrame,
		},
		{name: "smaller than a frame", size: bytesPerFrame - 1, wantBytes: 0},
		{name: "empty", size: 0, wantBytes: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := newPCMReader(&rampSource{})
			buf := make([]byte, tt.size)

			n, err := reader.Read(buf)
			require.NoError(t, err)
			assert.Equal(t, tt.wantBytes, n)

			for i := range n / bytesPerFrame {
				off := i * bytesPerFrame
				left := math.Float32frombits(binary.LittleEndian.Uint32(buf[off:]))
				right := math.Float32frombits(binary.LittleEndian.Uint32(buf[off+bytesPerSample:]))

				assert.InDelta(t, float32(i), left, 0)
				assert.InDelta(t, -float32(i), right, 0)
			}
		})
	}
}

// TestPCMReaderReusesScratch covers that Read pulls only the frames it returns and keeps its
// largest scratch buffer for later reads.
func TestPCMReaderReusesScratch(t *testing.T) {
	t.Parallel()

	src := &rampSource{}
	reader := newPCMReader(src)

	_, err := reader.Read(make([]byte, 8*bytesPerFrame))
	require.NoError(t, err)
	_, err = reader.Read(make([]byte, 2*bytesPerFrame))
	require.NoError(t, err)

	assert.InDelta(t, 10.0, src.next, 0, "each Read pulls exactly the frames it returns")
	assert.Len(t, reader.frames, 8)
}

// TestPCMReaderSeekRunsFlush covers that Seek runs the flush callback when one is set and
// always reports position zero.
func TestPCMReaderSeekRunsFlush(t *testing.T) {
	t.Parallel()

	t.Run("with callback", func(t *testing.T) {
		t.Parallel()

		calls := 0
		reader := newPCMReader(&rampSource{})
		reader.onFlush = func() { calls++ }

		pos, err := reader.Seek(123, io.SeekCurrent)
		require.NoError(t, err)
		assert.Zero(t, pos)
		assert.Equal(t, 1, calls)
	})

	t.Run("without callback", func(t *testing.T) {
		t.Parallel()

		reader := newPCMReader(&rampSource{})

		pos, err := reader.Seek(0, io.SeekStart)
		require.NoError(t, err)
		assert.Zero(t, pos)
	})
}
