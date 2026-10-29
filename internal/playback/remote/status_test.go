// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestStatusOf covers the wire form carrying the current entry's display metadata, the queue's
// length and version and the error text. It never carries the reference a source opens. An
// entry that opens carries its status beside loading.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	st := playback.State{
		Err: errRefused,
		Queue: []playback.Entry{
			{Item: playback.Item{Source: "local", Ref: "/a.flac", Title: "Before"}, ID: 2},
			{
				Item: playback.Item{
					Source: "subsonic", Ref: "secret-ref", Title: "Teardrop", Artist: "Massive Attack",
					Album: "Mezzanine", Year: 1998, Duration: 329 * time.Second,
				},
				ID: 3,
			},
		},
		Version: 2, QueueVersion: 7, Current: 3, Position: 1500 * time.Millisecond, Duration: 329 * time.Second,
		Volume: 0.25, Status: playback.StatusPaused, Repeat: playback.RepeatOff, Shuffle: false,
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
}

// TestParseRepeat covers every mode name and an unknown one.
func TestParseRepeat(t *testing.T) {
	t.Parallel()

	for _, mode := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
		got, err := ParseRepeat(mode.String())
		require.NoError(t, err)
		assert.Equal(t, mode, got)
	}

	_, err := ParseRepeat("twice")
	require.ErrorIs(t, err, ErrUnknownRepeat)
}
