// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// brokenDecoder is a decoder that panics once it has given some frames, or as it seeks. A decoder
// of a malformed file may do the same.
type brokenDecoder struct {
	seqStream

	// after is how many frames it gives before it panics.
	after int
}

// Stream gives frames until after and then panics.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: whether the stream goes on.
func (p *brokenDecoder) Stream(samples [][2]float64) (int, bool) {
	if p.pos >= p.after {
		panic("block size 0")
	}

	return p.seqStream.Stream(samples[:min(len(samples), p.after-p.pos)])
}

// Seek panics.
//
// Returns:
//   - error: never.
func (*brokenDecoder) Seek(int) error {
	panic("negative chunk size")
}

// TestGuardedStream covers a decoder that panics. The guard gives nothing more and reports the
// panic as its failure. A decoder that does not panic passes through as it is.
func TestGuardedStream(t *testing.T) {
	t.Parallel()

	guard := Guard(&brokenDecoder{id: 1, frames: 100, after: 0})
	samples := make([][2]float64, 8)

	for range 2 {
		filled, ok := guard.Stream(samples)
		assert.Zero(t, filled)
		assert.False(t, ok)
		require.ErrorIs(t, guard.Err(), errDecoderPanic)
	}

	plain := Guard(&seqStream{id: 1, frames: 4, failAt: 2})
	filled, ok := plain.Stream(samples)
	assert.Equal(t, 2, filled)
	assert.True(t, ok)

	_, ok = plain.Stream(samples)
	assert.False(t, ok)
	require.ErrorIs(t, plain.Err(), errBroken, "the decoder's own failure passes through")
}
