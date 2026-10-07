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

// line returns row y of a 37x7 render of st.
func line(t *testing.T, st *playback.State, y int) string {
	t.Helper()

	rows := strings.Split(render(37, 7, st, &view{}, gofiPalette(t)).Plain(), "\n")

	return rows[y]
}

// TestPlayerStates covers the controls row for paused playback and for repeat one, shuffle
// and full volume, and the idle player shown when nothing is playing.
func TestPlayerStates(t *testing.T) {
	t.Parallel()

	paused := designState()
	paused.Status = playback.StatusPaused
	assert.Equal(t, "  ⇄  ▏◀   ▶   ▶▕  ↻    ♪ ▁▂▃▄▅  72%  ", line(t, &paused, 5))

	modes := designState()
	modes.Repeat = playback.RepeatOne
	modes.Shuffle = true
	modes.Volume = 1
	assert.Equal(t, "  ⇄  ▏◀  ▐ ▌  ▶▕  ↻1   ♪ ▁▂▃▄▅ 100%  ", line(t, &modes, 5))

	idle := playback.State{Volume: 1}
	assert.Equal(t, "  Nothing playing                    ", line(t, &idle, 1))
	assert.Equal(t, "  Pick something from your library   ", line(t, &idle, 2))
	assert.Equal(t, "  0:00 ●────────────────────── 0:00  ", line(t, &idle, 4))
}

// TestLongTextIsTruncated covers the title row cutting a long title, or a long artist after
// the title, with an ellipsis.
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

// TestSourceLabel covers sourceLabel naming known, empty and unknown sources, and clock
// formatting hours and clamping negative durations to zero.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Local", sourceLabel("local"))
	assert.Equal(t, "Internet radio", sourceLabel("radio"))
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
