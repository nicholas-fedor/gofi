// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestOnState covers when a session ends:
//   - not while an item opens or plays.
//   - at the end of the queue once something played.
//   - with a failure saying none of the files can be played once the items tried failed to
//     open before anything played.
func TestOnState(t *testing.T) {
	t.Parallel()

	queued := []queue.Entry{{Item: queue.Item{Title: "Angel"}, ID: 1}}
	opening := playback.State{Queue: queued, Current: 1, Status: playback.StatusPlaying, Loading: true}
	heard := playback.State{Queue: queued, Current: 1, Status: playback.StatusPlaying}
	failed := playback.State{Queue: queued, Current: 1, Status: playback.StatusStopped, Err: errors.New("gone")}
	ended := playback.State{Queue: queued, Status: playback.StatusStopped}

	// tests lists the states in order, with whether the last one ends the session and how.
	tests := []struct {
		err    error
		name   string
		states []playback.State
		done   bool
	}{
		{name: "opening", states: []playback.State{ended, opening}},
		{name: "playing", states: []playback.State{opening, heard}},
		{name: "end of the queue", states: []playback.State{opening, heard, ended}, done: true},
		{name: "nothing opened", states: []playback.State{opening, failed}, done: true, err: errNothingPlayable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := &player{out: &bytes.Buffer{}, ctrl: nil, state: playback.State{}, started: false}

			var (
				done bool
				err  error
			)

			for i := range tt.states {
				done, err = p.onState(&tt.states[i])
			}

			assert.Equal(t, tt.done, done)
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestPlayFilesWithoutFiles covers the refusal of a debug play session without files in its
// options.
func TestPlayFilesWithoutFiles(t *testing.T) {
	t.Parallel()

	err := playFiles(t.Context(), playOptions{Out: &bytes.Buffer{}})
	require.ErrorIs(t, err, errNoFiles)
}

// TestStatusLine covers the status line for these tracks:
//   - a playing track.
//   - a paused track with repeat, shuffle, and an hour-long duration.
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
