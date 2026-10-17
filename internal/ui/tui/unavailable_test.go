// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestUnavailableRows covers a YouTube playlist's videos its source found unavailable: their
// rows dim with unavailable in place of the channel, they never warm, and playing the playlist
// leaves them out, starting from the next video that can play, so nothing asks for them.
func TestUnavailableRows(t *testing.T) {
	t.Parallel()

	videos := likedVideos()[:20]
	m, lister, ctrl, advance := warmModel(t, videos[1].Ref, videos[2].Ref)
	detail := m.view.lists.shelf.detail

	row := detailRow(detail, 1, "2", &playback.Item{})
	assert.True(t, row.Pending, "the row dims")
	assert.Equal(t, table.Unavailable, row.Cells[2])
	assert.Contains(t, plainFrame(m), table.Unavailable)

	lister.reset()
	send(m, keyRune('j'))
	advance(warmDwell)
	assert.Nil(t, send(m, warmDueMsg{gen: m.view.warm.gen}), "an unavailable video never warms")

	kept := slices.Concat(videos[:1], videos[3:])
	items := playlistQueue(kept, playback.Origin{Source: boardYouTubeKey, Ref: detail.album.Ref})

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	drain(t, m, send(m, keyCode(tea.KeyEnter)))
	assert.Nil(t, detail.addTrack(), "an unavailable video is not queued either")

	warmed, _ := lister.seen()
	assert.NotContains(t, warmed, videos[1].Ref)
}

// TestAvailableQueue covers leaving the unavailable tracks out of a list's queue and where the
// play starts: at the track under the cursor, at the first after it that can play, or past the
// end when none can.
func TestAvailableQueue(t *testing.T) {
	t.Parallel()

	tracks := []sources.Track{{Source: "yt", Ref: "a"}, {Source: "yt", Ref: "b"}, {Source: "yt", Ref: "c"}}
	items := playlistQueue(tracks, playback.Origin{Source: "", Ref: ""})
	gone := func(_, ref string) sources.Availability { return heldIf(ref == "b" || ref == "c") }

	// tests are the cursors and where the play starts.
	tests := []struct {
		name   string
		cursor int
		start  int
	}{
		{name: "on a video that plays", cursor: 0, start: 0},
		{name: "on an unavailable one with none after", cursor: 1, start: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kept, start := availableQueue(items, tracks, tt.cursor, gone)
			assert.Equal(t, items[:1], kept)
			assert.Equal(t, tt.start, start)
		})
	}

	kept, start := availableQueue(items, tracks, 1, nil)
	assert.Equal(t, items, kept, "without a check every track stays")
	assert.Equal(t, 1, start)

	middle, start := availableQueue(items, tracks, 1, func(_, ref string) sources.Availability { return heldIf(ref == "b") })
	assert.Equal(t, []playback.Item{items[0], items[2]}, middle)
	assert.Equal(t, 1, start, "the play starts at the first video after the cursor that can play")
}

// heldIf returns the availability of a track that is unavailable when held is true.
//
// Parameters:
//   - held: whether the track is held back.
//
// Returns:
//   - sources.Availability: [sources.Unavailable] or [sources.Available].
func heldIf(held bool) sources.Availability {
	if held {
		return sources.Unavailable
	}

	return sources.Available
}
