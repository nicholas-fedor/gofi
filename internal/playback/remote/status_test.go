// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// TestStatusOf covers the wire form having the current entry's display metadata, the queue's length
// and version, the error text, and the sleep timer while it is set.
//
// It never has the reference a source opens. For an entry that is opening, it has the status
// together with the loading flag.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	st := playback.State{
		Err: errRefused,
		Queue: []queue.Entry{
			{Item: queue.Item{Source: "local", Ref: "/a.flac", Title: "Before"}, ID: 2},
			{
				Item: queue.Item{
					Source: "subsonic", Ref: "secret-ref", Title: "Teardrop", Artist: "Massive Attack",
					Album: "Mezzanine", Year: 1998, Duration: 329 * time.Second,
				},
				ID: 3,
			},
		},
		Version: 2, QueueVersion: 7, Current: 3, Position: 1500 * time.Millisecond, Duration: 329 * time.Second,
		Volume: 0.25, Status: playback.StatusPaused, Repeat: queue.RepeatOff, Shuffle: false,
	}

	assert.Equal(t, Status{
		Status: "paused", Repeat: "off", Error: "refused",
		Entry: &Entry{
			Source: "subsonic", Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
			ID: 3, DurationMs: 329000, Year: 1998,
		},
		Version: 2, QueueVersion: 7, Current: 3, PositionMs: 1500, DurationMs: 329000, QueueLength: 2,
		Volume: 0.25, Shuffle: false,
	}, statusOf(&st))

	empty := statusOf(&playback.State{})
	assert.Empty(t, empty.Error, "no error has no text")
	assert.Nil(t, empty.Entry, "no entry is current")

	st.Status, st.Loading = playback.StatusPlaying, true
	opening := statusOf(&st)
	assert.Equal(t, "playing", opening.Status, "an entry that opens carries what it does once it opens")
	assert.True(t, opening.Loading)

	assert.Nil(t, opening.Sleep, "an off timer is left out")

	st.Sleep = sleep.Timer{At: time.UnixMilli(1_800_000_000_000), TrackEnd: false}
	timed := statusOf(&st)
	require.NotNil(t, timed.Sleep)
	assert.Equal(t, Sleep{AtMs: 1_800_000_000_000, TrackEnd: false}, *timed.Sleep)
	assert.Equal(t, st.Sleep, timed.Sleep.Timer(), "the wire form reads back")

	st.Sleep = sleep.Timer{At: time.Time{}, TrackEnd: true}
	assert.Equal(t, st.Sleep, statusOf(&st).Sleep.Timer(), "a timer for the end of the track reads back")
}

// TestParseRepeat covers the name of each repeat mode and an unknown name.
func TestParseRepeat(t *testing.T) {
	t.Parallel()

	for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
		got, err := ParseRepeat(mode.String())
		require.NoError(t, err)
		assert.Equal(t, mode, got)
	}

	_, err := ParseRepeat("twice")
	require.ErrorIs(t, err, errUnknownRepeat)
}
