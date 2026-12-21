// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sleep

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestTimer covers a timer set for a time, one for the end of a track, and the zero timer. It
// checks whether each is on, whether it is due before, at, and after its time, and the time it has
// left.
func TestTimer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 4, 22, 0, 0, 0, time.UTC)
	in := In(now, 30*time.Minute)

	assert.True(t, in.On())
	assert.False(t, in.Due(now.Add(29*time.Minute)))
	assert.True(t, in.Due(now.Add(30*time.Minute)), "due at its time")
	assert.True(t, in.Due(now.Add(time.Hour)))
	assert.Equal(t, 10*time.Minute, in.Left(now.Add(20*time.Minute)))
	assert.Zero(t, in.Left(now.Add(time.Hour)), "no less than 0")

	end := Timer{At: time.Time{}, TrackEnd: true}
	assert.True(t, end.On())
	assert.False(t, end.Due(now.Add(time.Hour)), "the end of a track is no time")
	assert.Zero(t, end.Left(now))

	var off Timer
	assert.False(t, off.On())
	assert.False(t, off.Due(now))
}
