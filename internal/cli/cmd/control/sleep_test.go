// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/control/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// TestSetSleep covers these cases:
//   - a duration, minutes, end, and off, each of which sets its timer.
//   - an argument that is none of them.
//   - no argument printing the timer as off, a time left, or the end of the track.
//   - a failed status call naming what failed.
func TestSetSleep(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.UnixMilli(1_800_000_000_000)
	player := mocks.NewMockPlayer(t)

	for _, timer := range []sleep.Timer{
		sleep.In(now, 90*time.Minute), sleep.In(now, 45*time.Minute), {At: time.Time{}, TrackEnd: true}, {},
	} {
		player.EXPECT().SetSleep(mock.Anything, timer).Return(nil).Once()
	}

	var out bytes.Buffer

	require.NoError(t, setSleep(ctx, player, []string{"1h30m"}, &out, now))
	require.NoError(t, setSleep(ctx, player, []string{"45"}, &out, now))
	require.NoError(t, setSleep(ctx, player, []string{"end"}, &out, now))
	require.NoError(t, setSleep(ctx, player, []string{"off"}, &out, now))
	require.ErrorIs(t, setSleep(ctx, player, []string{"soon"}, &out, now), errBadSleep)
	require.ErrorIs(t, setSleep(ctx, player, []string{"0"}, &out, now), errBadSleep, "a timer takes some time")
	assert.Empty(t, out.String(), "setting the timer prints nothing")

	off := designStatus()
	set := designStatus()
	set.Sleep = &remote.Sleep{AtMs: now.Add(24 * time.Minute).UnixMilli(), TrackEnd: false}
	end := designStatus()
	end.Sleep = &remote.Sleep{AtMs: 0, TrackEnd: true}

	for _, st := range []remote.Status{off, set, end} {
		player.EXPECT().Status(mock.Anything).Return(st, nil).Once()
		require.NoError(t, setSleep(ctx, player, nil, &out, now))
	}

	assert.Equal(t, "sleep off\nsleep in 24 min\nsleep at the end of the track\n", out.String())

	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Once()
	require.EqualError(t, setSleep(ctx, player, nil, &out, now), "sleep: write refused")
}

// TestSleepText covers the last seconds of a timer reading as a minute rather than none.
func TestSleepText(t *testing.T) {
	t.Parallel()

	now := time.UnixMilli(1_800_000_000_000)

	assert.Equal(t, "in 1 min", sleepText(sleep.In(now, 10*time.Second), now))
	assert.Equal(t, "in 1 min", sleepText(sleep.In(now, -time.Second), now), "a timer that ran out reads as a minute")
}
