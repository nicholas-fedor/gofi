// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLiveRing covers the live buffer as a ring: frames come out in the order they went in
// across the end of the ring, room counts what is free, and a full ring waits for room until
// its context ends.
func TestLiveRing(t *testing.T) {
	t.Parallel()

	live := &Live{ring: make([][2]float64, 4), space: make(chan struct{}, 1)}

	live.push([][2]float64{{1, 1}, {2, 2}, {3, 3}})

	out := make([][2]float64, 2)
	assert.Equal(t, 2, live.takeLocked(out))
	assert.Equal(t, [][2]float64{{1, 1}, {2, 2}}, out)

	assert.Equal(t, 3, live.room(t.Context()))

	live.push([][2]float64{{4, 4}, {5, 5}, {6, 6}})

	out = make([][2]float64, 5)
	assert.Equal(t, 4, live.takeLocked(out), "only what the ring holds comes out")
	assert.Equal(t, [][2]float64{{3, 3}, {4, 4}, {5, 5}, {6, 6}, {}}, out)

	live.push([][2]float64{{7, 7}, {8, 8}, {9, 9}, {10, 10}})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.Zero(t, live.room(ctx), "a full ring waits until ctx ends")
}
