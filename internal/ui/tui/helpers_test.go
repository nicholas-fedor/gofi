// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// mmss builds a duration from minutes and seconds.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show.
func designState() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []struct {
		title  string
		length time.Duration
	}{
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
		{"Glory Box", mmss(5, 6)},
		{"Roads", mmss(5, 5)},
		{"Sour Times", mmss(4, 11)},
		{"La femme d’argent", mmss(7, 11)},
		{"Sexy Boy", mmss(4, 58)},
		{"Kelly Watch the Stars", mmss(3, 44)},
		{"All I Need", mmss(4, 28)},
	}

	queue := make([]playback.Entry, 0, len(tracks))
	for i, t := range tracks {
		queue = append(queue, playback.Entry{ID: uint64(i + 1), Item: playback.Item{
			Source:   "navidrome",
			Title:    t.title,
			Artist:   "Massive Attack",
			Album:    "Mezzanine",
			Year:     1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue:    queue,
		Current:  1,
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// gofiPalette returns the palette of the first built-in theme, gofi dark, which the design
// renders use.
func gofiPalette(t *testing.T) *palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := newPalette(themes[0])

	return &p
}
