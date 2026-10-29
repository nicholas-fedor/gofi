// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestRadioActions covers playing a station in place of the queue, from its start, and adding
// one to the queue. Each one's failure names what failed.
func TestRadioActions(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	item := itemOf(&boardStations()[0])

	require.NoError(t, play(t.Context(), player, &item))
	require.NoError(t, enqueue(t.Context(), player, &item))
	assert.Equal(t, [][]playback.Item{{item}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]playback.Item{{item}}, player.added)

	player.err = errRadio

	err := play(t.Context(), player, &item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "play station")

	err = enqueue(t.Context(), player, &item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "add station")
}
