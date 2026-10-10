// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestRadioActions covers playing a station in place of the queue from its start, adding one to
// the queue, and each one's failure naming what failed.
func TestRadioActions(t *testing.T) {
	t.Parallel()

	player := &fakeRadioPlayer{}
	item := radioItem(&radioBoardStations()[0])

	require.NoError(t, radioPlay(t.Context(), player, item))
	require.NoError(t, radioQueue(t.Context(), player, item))
	assert.Equal(t, [][]playback.Item{{item}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]playback.Item{{item}}, player.added)

	player.err = errRadio

	err := radioPlay(t.Context(), player, item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "play station")

	err = radioQueue(t.Context(), player, item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "add station")
}
