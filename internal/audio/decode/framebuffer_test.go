// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFrameBufferRing covers the frame buffer as a ring. Frames come out in the order they went in
// across the end of the ring. The room counts what is free. A full ring waits for room until its
// context ends.
func TestFrameBufferRing(t *testing.T) {
	t.Parallel()

	buffer := &frameBuffer{ring: make([][2]float64, 4), space: make(chan struct{}, 1), filled: make(chan struct{})}

	buffer.push([][2]float64{{1, 1}, {2, 2}, {3, 3}})

	out := make([][2]float64, 2)
	assert.Equal(t, 2, buffer.takeLocked(out))
	assert.Equal(t, [][2]float64{{1, 1}, {2, 2}}, out)

	assert.Equal(t, 3, buffer.room(t.Context()))

	buffer.push([][2]float64{{4, 4}, {5, 5}, {6, 6}})

	out = make([][2]float64, 5)
	assert.Equal(t, 4, buffer.takeLocked(out), "only what the ring holds comes out")
	assert.Equal(t, [][2]float64{{3, 3}, {4, 4}, {5, 5}, {6, 6}, {}}, out)

	buffer.push([][2]float64{{7, 7}, {8, 8}, {9, 9}, {10, 10}})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.Zero(t, buffer.room(ctx), "a full ring waits until ctx ends")
}
