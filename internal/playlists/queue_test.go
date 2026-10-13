// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestTake covers which queue items an add takes: the current item, every item in play order
// rather than added order, and the refusals of no current item, an empty queue and an unknown
// pick.
func TestTake(t *testing.T) {
	t.Parallel()

	queue := playback.Saved{
		Items: songs("A", "B", "C"), Order: []int{2, 0, 1}, Current: 1, Position: 0, Volume: 1,
		Repeat: playback.RepeatOff, Shuffle: true,
	}

	current, err := Take(&queue, PickCurrent)
	require.NoError(t, err)
	assert.Equal(t, songs("B"), current)

	all, err := Take(&queue, PickQueue)
	require.NoError(t, err)
	assert.Equal(t, songs("C", "A", "B"), all)

	_, err = Take(&queue, Pick(0))
	require.ErrorIs(t, err, ErrBadPick)

	stopped := playback.Saved{
		Items: nil, Order: nil, Current: -1, Position: 0, Volume: 1, Repeat: playback.RepeatOff, Shuffle: false,
	}

	_, err = Take(&stopped, PickCurrent)
	require.ErrorIs(t, err, ErrNothingPlaying)

	_, err = Take(&stopped, PickQueue)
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
