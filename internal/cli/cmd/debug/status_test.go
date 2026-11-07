// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestStatusLine covers the status line for these tracks:
//   - a playing track.
//   - a paused track with repeat, shuffle and an hour-long duration.
//   - a track that opens.
func TestStatusLine(t *testing.T) {
	t.Parallel()

	st := playback.State{
		Status:   playback.StatusPlaying,
		Position: 83 * time.Second,
		Duration: 296 * time.Second,
		Volume:   0.7,
	}
	assert.Equal(t, "playing 1:23 / 4:56  vol 70%", statusLine(&st))

	st.Status = playback.StatusPaused
	st.Repeat = queue.RepeatOne
	st.Shuffle = true
	st.Duration = 2*time.Hour + 5*time.Second
	assert.Equal(t, "paused  1:23 / 2:00:05  vol 70%  repeat one  shuffle", statusLine(&st))

	st.Status, st.Loading = playback.StatusPlaying, true
	assert.Equal(t, "loading 1:23 / 2:00:05  vol 70%  repeat one  shuffle", statusLine(&st))
}

// TestNextRepeat covers the repeat cycle off, all, one, and back to off, with unknown modes
// falling back to off.
func TestNextRepeat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, queue.RepeatAll, nextRepeat(queue.RepeatOff))
	assert.Equal(t, queue.RepeatOne, nextRepeat(queue.RepeatAll))
	assert.Equal(t, queue.RepeatOff, nextRepeat(queue.RepeatOne))
	assert.Equal(t, queue.RepeatOff, nextRepeat(queue.Repeat(9)))
}
