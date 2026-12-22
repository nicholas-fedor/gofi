// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// playingState returns a snapshot of Dissolved Girl by Massive Attack from Mezzanine, in the status
// passed in.
//
// Parameters:
//   - status: the status.
//
// Returns:
//   - playback.State: the snapshot.
func playingState(status playback.Status) playback.State {
	item := queue.Item{Title: "Dissolved Girl", Artist: "Massive Attack", Album: "Mezzanine"}

	return playback.State{
		Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: status, Volume: 0.5,
		Repeat: queue.RepeatAll, Shuffle: true,
	}
}

// labels returns the labels of items from the top down, with a separator as - and a submenu's
// labels in brackets after its item.
//
// Parameters:
//   - items: the menu items.
//
// Returns:
//   - []string: the labels.
func labels(items []menuItem) []string {
	out := make([]string, 0, len(items))

	for _, it := range items {
		switch {
		case it.separator:
			out = append(out, "-")
		case len(it.children) > 0:
			out = append(out, it.label+" "+labelsOf(it.children))
		default:
			out = append(out, it.label)
		}
	}

	return out
}

// labelsOf returns a submenu's labels in brackets.
//
// Parameters:
//   - items: the submenu's items.
//
// Returns:
//   - string: the labels.
func labelsOf(items []menuItem) string {
	text := "["

	var textSb49 strings.Builder
	for i, it := range items {
		if i > 0 {
			textSb49.WriteString(" ")
		}

		textSb49.WriteString(it.label)
	}
	text += textSb49.String()

	return text + "]"
}

// TestMenuOf covers the menu while a track plays, from the tray menu board:
//   - the title and the artist as a header nothing chooses.
//   - Pause and the skips.
//   - a checked Shuffle and the Repeat submenu with All chosen.
//   - Open gofi and Quit gofi.
func TestMenuOf(t *testing.T) {
	t.Parallel()

	st := playingState(playback.StatusPlaying)
	items := menuOf(&st)

	assert.Equal(t, []string{
		"Dissolved Girl", "Massive Attack", "-", "Pause", "Previous", "Next", "-", "Shuffle",
		"Repeat [Off All One]", "-", "Open gofi", "Quit gofi",
	}, labels(items))

	assert.False(t, items[0].enabled, "the header is not chosen")
	assert.True(t, items[3].enabled)
	assert.Equal(t, actToggle, items[3].act)
	assert.True(t, items[7].checked, "shuffle is on")
	assert.Equal(t, toggleCheck, items[7].toggle)

	repeat := items[8].children
	require.Len(t, repeat, 3)
	assert.Equal(t, []bool{false, true, false}, []bool{repeat[0].checked, repeat[1].checked, repeat[2].checked})
	assert.Equal(t, toggleRadio, repeat[1].toggle)
}

// TestMenuOfStates covers the menu as playback changes:
//   - Play while paused.
//   - a station's song with the station in the artist's place.
//   - nothing queued says so with the playback controls off.
func TestMenuOfStates(t *testing.T) {
	t.Parallel()

	paused := playingState(playback.StatusPaused)
	assert.Equal(t, "Play", menuOf(&paused)[3].label)

	stream := playingState(playback.StatusPlaying)
	stream.Queue[0].Item = queue.Item{Title: "Groove Salad", Artist: "", Album: ""}
	stream.StreamTitle = "Boards of Canada - Roygbiv"
	assert.Equal(t, []string{"Boards of Canada - Roygbiv", "Groove Salad"}, labels(menuOf(&stream))[:2])

	var empty playback.State

	items := menuOf(&empty)
	assert.Equal(t, []string{"Nothing playing", "-", "Play", "Previous", "Next"}, labels(items)[:5])

	for _, it := range items[2:5] {
		assert.False(t, it.enabled, it.label)
	}

	untitled := playingState(playback.StatusPlaying)
	untitled.Queue[0].Item.Artist = ""
	assert.Equal(t, "-", labels(menuOf(&untitled))[1], "no artist, no artist line")
}

// TestTooltipOf covers the tooltip, from the tooltip boards. The title comes over the artist and
// the album, with Paused before it while paused. With nothing playing, the tooltip says Nothing
// playing.
func TestTooltipOf(t *testing.T) {
	t.Parallel()

	playing := playingState(playback.StatusPlaying)
	assert.Equal(t, "Dissolved Girl\nMassive Attack · Mezzanine", tooltipOf(&playing))

	paused := playingState(playback.StatusPaused)
	assert.Equal(t, "Paused · Dissolved Girl\nMassive Attack · Mezzanine", tooltipOf(&paused))

	bare := playingState(playback.StatusPlaying)
	bare.Queue[0].Item.Artist, bare.Queue[0].Item.Album = "", ""
	assert.Equal(t, "Dissolved Girl", tooltipOf(&bare))

	var empty playback.State

	assert.Equal(t, "Nothing playing", tooltipOf(&empty))
}
