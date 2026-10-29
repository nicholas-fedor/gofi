// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestAddPicked covers adding from the queue the library reads:
//   - a library given no queue has nothing playing and nothing queued.
//   - the current item or every item in play order goes to the playlist.
//   - the failure to read the queue comes back as it is.
func TestAddPicked(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t)

	_, err := lib.AddPicked(ctx, "Mix", playback.PickCurrent)
	require.ErrorIs(t, err, playback.ErrNothingPlaying)

	_, err = lib.AddPicked(ctx, "Mix", playback.PickQueue)
	require.ErrorIs(t, err, playback.ErrQueueEmpty)

	queue := playback.Saved{Items: songs("A", "B", "C"), Order: []int{2, 0, 1}, Current: 0}
	lib.UseQueue(func(context.Context) (playback.Saved, error) { return queue, nil })

	added, err := lib.AddPicked(ctx, "Mix", playback.PickCurrent)
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added)

	added, err = lib.AddPicked(ctx, "Mix", playback.PickQueue)
	require.NoError(t, err)
	assert.Equal(t, 3, added.Added)
	assert.Equal(t, []string{"A", "C", "A", "B"}, titles(t, lib, "Mix"))

	lib.UseQueue(func(context.Context) (playback.Saved, error) { return playback.Saved{}, errRefused })

	_, err = lib.AddPicked(ctx, "Mix", playback.PickCurrent)
	require.ErrorIs(t, err, errRefused)
}
