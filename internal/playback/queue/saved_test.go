// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTake covers which queue items a pick takes. It takes the current item, or every item in play
// order rather than added order. It also covers the refusals of no current item, an empty queue,
// and an unknown pick.
func TestTake(t *testing.T) {
	t.Parallel()

	queue := Saved{
		Items: items("A", "B", "C"), Order: []int{2, 0, 1}, Current: 1, Position: 0, Volume: 1,
		Repeat: RepeatOff, Shuffle: true,
	}

	current, err := queue.Take(PickCurrent)
	require.NoError(t, err)
	assert.Equal(t, items("B"), current)

	all, err := queue.Take(PickQueue)
	require.NoError(t, err)
	assert.Equal(t, items("C", "A", "B"), all)

	_, err = queue.Take(Pick(0))
	require.ErrorIs(t, err, ErrBadPick)

	stopped := Saved{
		Items: nil, Order: nil, Current: -1, Position: 0, Volume: 1, Repeat: RepeatOff, Shuffle: false,
	}

	_, err = stopped.Take(PickCurrent)
	require.ErrorIs(t, err, ErrNothingPlaying)

	_, err = stopped.Take(PickQueue)
	require.ErrorIs(t, err, ErrQueueEmpty)
}

// TestPicks covers a pick's name as the protocol sends it and reading it back.
func TestPicks(t *testing.T) {
	t.Parallel()

	for _, pick := range []Pick{PickCurrent, PickQueue} {
		parsed, err := ParsePick(pick.String())
		require.NoError(t, err)
		assert.Equal(t, pick, parsed)
	}

	assert.Equal(t, "unknown", Pick(0).String())

	_, err := ParsePick("everything")
	require.ErrorIs(t, err, ErrBadPick)
}
