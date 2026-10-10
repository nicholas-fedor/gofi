// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// renderRows returns the rows of a plain render of st at the given size, listing the design
// albums.
func renderRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	vw := designView(t, "compact-albums")

	return strings.Split(render(width, height, st, &vw, gofiPalette(t)).Plain(), "\n")
}

// line returns row y of a 37x7 render of st.
func line(t *testing.T, st *playback.State, y int) string {
	t.Helper()

	return renderRows(t, 37, 7, st)[y]
}

// TestPlayerStates covers the 37x7 player for paused playback, for repeat one with shuffle
// and full volume, and with nothing playing.
func TestPlayerStates(t *testing.T) {
	t.Parallel()

	paused := designState()
	paused.Status = playback.StatusPaused

	modes := designState()
	modes.Repeat = playback.RepeatOne
	modes.Shuffle = true
	modes.Volume = 1

	idle := playback.State{Volume: 1}

	// tests lists a state with the rows it should draw, keyed by row.
	tests := []struct {
		name  string
		st    *playback.State
		wants map[int]string
	}{
		{
			name:  "paused shows the play glyph on the center column",
			st:    &paused,
			wants: map[int]string{3: "         ⇄   ▏◀   ▶   ▶▕   ↻  ♪ 72%  "},
		},
		{
			name:  "a wide repeat glyph drops the note before the percentage",
			st:    &modes,
			wants: map[int]string{3: "         ⇄   ▏◀  ▐ ▌  ▶▕   ↻1  100%  "},
		},
		{
			name: "idle shows no volume or times and an empty bar",
			st:   &idle,
			wants: map[int]string{
				1: "           Nothing playing           ",
				3: "         ⇄   ▏◀   ▶   ▶▕   ↻         ",
				5: "       ───────────────────────       ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for y, want := range tt.wants {
				assert.Equal(t, want, line(t, tt.st, y), "row %d", y)
			}
		})
	}
}

// TestLongTextIsTruncated covers the centered info line cutting a long title, or a long artist
// after the title, with an ellipsis.
func TestLongTextIsTruncated(t *testing.T) {
	t.Parallel()

	st := designState()
	st.Queue[0].Item.Title = "Dissolved Girl (Extended Version Remastered)"
	assert.Equal(t, "  Dissolved Girl (Extended Version…  ", line(t, &st, 1))

	st = designState()
	st.Queue[0].Item.Title = "Teardrop"
	st.Queue[0].Item.Artist = "Massive Attack featuring Elizabeth Fraser"
	assert.Equal(t, "  Teardrop · Massive Attack featur…  ", line(t, &st, 1))
}

// TestNextItem covers the next track following the current one, and no next track at the end
// of the queue or when nothing is current.
func TestNextItem(t *testing.T) {
	t.Parallel()

	st := designState()
	item, ok := nextItem(&st)
	require.True(t, ok)
	assert.Equal(t, "Man Next Door", item.Title)

	st.Current = st.Queue[len(st.Queue)-1].ID
	_, ok = nextItem(&st)
	assert.False(t, ok, "the last track has nothing after it")

	_, ok = nextItem(&playback.State{Queue: st.Queue})
	assert.False(t, ok, "an idle player has no next track")
}

// TestCentered covers centering leaving the odd cell on the left and never starting before the
// span.
func TestCentered(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1, centered(33, 31))
	assert.Equal(t, 5, centered(40, 31))
	assert.Equal(t, 0, centered(10, 20), "text wider than the span starts at its left edge")
}

// TestSourceLabel covers sourceLabel naming known, empty and unknown sources, and clock
// formatting hours and clamping negative durations to zero.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Local", sourceLabel("local"))
	assert.Equal(t, "Navidrome", sourceLabel("navidrome:3"))
	assert.Equal(t, "Internet radio", sourceLabel("radio"))
	assert.Equal(t, "YouTube", sourceLabel("youtube:7"))
	assert.Equal(t, "Unknown", sourceLabel(""))
	assert.Equal(t, "Funkwhale", sourceLabel("funkwhale"))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", clock(-time.Second))
}

// TestCurrentStreamTitle covers a radio station showing what is on air as the title and the
// station in the artist's place.
func TestCurrentStreamTitle(t *testing.T) {
	t.Parallel()

	st := playback.State{
		StreamTitle: "Air - La femme d'argent",
		Queue:       []playback.Entry{{Item: playback.Item{Source: "radio", Ref: "http://x", Title: "Groove Salad"}, ID: 1}},
		Current:     1,
	}

	item, ok := current(&st)
	require.True(t, ok)
	assert.Equal(t, "Air - La femme d'argent", item.Title)
	assert.Equal(t, "Groove Salad", item.Artist)
}
