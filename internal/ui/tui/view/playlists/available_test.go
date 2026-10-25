// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestAvailabilityOf covers how much of a track its source lets gofi play: all of it without a
// check, and what the check says otherwise.
func TestAvailabilityOf(t *testing.T) {
	t.Parallel()

	preview := sources.Track{Source: designtest.SoundCloudKey, Ref: previewRef}

	assert.Equal(t, sources.Available, availabilityOf(nil, &preview))
	assert.False(t, isGone(nil, &preview))
	assert.Equal(t, sources.PreviewOnly, availabilityOf(soundCloudAvailability, &preview))
	assert.True(t, isGone(soundCloudAvailability, &preview))
}

// TestAvailableQueue covers the queue items of a list without its tracks known to be unavailable,
// which start at the track under the cursor or the first after it that can play, or past the end
// when none can.
func TestAvailableQueue(t *testing.T) {
	t.Parallel()

	tracks := soundCloudDetail(t).list.Tracks
	items := queueOf(tracks, media.Origin{Source: designtest.SoundCloudKey, Ref: "likes"})

	// tests lists the cursors with the start each gives.
	tests := []struct {
		name   string
		cursor int
		start  int
	}{
		{"on a preview", 0, 0},
		{"on the track that plays", 2, 0},
		{"past the end", 3, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kept, start := availableQueue(items, tracks, tt.cursor, soundCloudAvailability)

			assert.Equal(t, []playback.Item{items[2]}, kept)
			assert.Equal(t, tt.start, start)
		})
	}

	kept, start := availableQueue(items, tracks, 1, nil)
	assert.Equal(t, items, kept, "without a check every track plays")
	assert.Equal(t, 1, start)
}

// TestHeldBack covers enter leaving alone a SoundCloud track that does not play in full, while a
// YouTube video found unavailable is no such track.
func TestHeldBack(t *testing.T) {
	t.Parallel()

	detail := soundCloudDetail(t)
	assert.True(t, detail.heldBack())

	detail.list.Pos.Cursor = 2
	assert.False(t, detail.heldBack())

	detail.list.Pos.Cursor = 0
	detail.album.Source = designtest.YouTubeKey
	assert.False(t, detail.heldBack(), "enter plays from the next video that can play")
}
