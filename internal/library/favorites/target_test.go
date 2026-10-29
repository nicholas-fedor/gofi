// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// errQueue is the failure of a queue that cannot be read.
var errQueue = errors.New("queue unreadable")

// queueOf returns a queue reader that reads queue, or fails with err when it is set.
//
// Parameters:
//   - queue: the queue.
//   - err: the read's failure, or nil.
//
// Returns:
//   - func(context.Context) (playback.Saved, error): the reader.
func queueOf(queue playback.Saved, err error) func(context.Context) (playback.Saved, error) {
	return func(context.Context) (playback.Saved, error) { return queue, err }
}

// TestMark covers what a target marks and unmarks:
//   - a station by its name, whatever the queue holds.
//   - the queue's current item or its album.
//   - nothing with no current item or a library given no queue.
//   - a queue that cannot be read.
func TestMark(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	_, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	fav, added, err := lib.Mark(ctx, Target{Station: "Groove Salad", Kind: KindStation})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, KindStation, fav.Kind)
	assert.Equal(t, "Groove Salad", fav.Title)

	_, _, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, playback.ErrNothingPlaying, "a library given no queue has no current item")

	lib.UseQueue(queueOf(playback.Saved{
		Items: []playback.Item{song("Angel"), song("Teardrop")}, Order: []int{0, 1}, Current: 1,
	}, nil))

	fav, added, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, "Teardrop", fav.Title)

	fav, added, err = lib.Mark(ctx, Target{Station: "", Kind: KindAlbum})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum}, fav.Key())

	fav, removed, err := lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, "Teardrop", fav.Title)

	_, removed, err = lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.False(t, removed)

	lib.UseQueue(queueOf(playback.Saved{Current: -1}, nil))

	_, _, err = lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, playback.ErrNothingPlaying)

	lib.UseQueue(queueOf(playback.Saved{}, errQueue))

	_, _, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, errQueue)

	_, _, err = lib.Mark(ctx, Target{Station: "nope", Kind: KindStation})
	require.ErrorIs(t, err, stations.ErrNoStation)
}
