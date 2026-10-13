// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestCompactPlayer covers the 80x24 player cutting long text before the controls, hiding the
// Next block on the last track, and showing the idle hint and an empty bar.
func TestCompactPlayer(t *testing.T) {
	t.Parallel()

	long := designState()
	long.Queue[0].Item.Title = "Dissolved Girl (Extended Version Remastered)"
	long.Queue[0].Item.Album = "Mezzanine (Deluxe Edition Remastered 2019)"
	long.Queue[1].Item.Title = "Man Next Door (Horace Andy Extended Mix Remastered)"

	last := designState()
	last.Current = last.Queue[len(last.Queue)-1].ID

	idle := playback.State{Volume: 1}

	// tests lists a state with the player rows it should draw, keyed by row.
	tests := []struct {
		name  string
		st    *playback.State
		wants map[int]string
	}{
		{
			name: "long text stops two cells before the mode boxes",
			st:   &long,
			wants: map[int]string{
				20: "   Dissolved Girl (E…  ╭───╮      ╭─────╮      ╭───╮  Man Next Door (Horace …   ",
				22: "   Mezzanine (Deluxe…  ╰───╯      ╰─────╯      ╰───╯         Mezzanine · 1998   ",
			},
		},
		{
			name: "the last track has no Next",
			st:   &last,
			wants: map[int]string{
				19: "── Now playing ─────────────────────────────────────────────────────────────────",
				21: "   Massive Attack      │ ⇄ │  ▏◀  │ ▐ ▌ │  ▶▕  │ ↻ │   ♪ 72%                    ",
			},
		},
		{
			name: "idle shows the hint whole, no volume and an empty bar",
			st:   &idle,
			wants: map[int]string{
				20: "   Nothing playing     ╭───╮      ╭─────╮      ╭───╮                            ",
				21: "   Pick something      │ ⇄ │  ▏◀  │  ▶  │  ▶▕  │ ↻ │                            ",
				22: "   from your library   ╰───╯      ╰─────╯      ╰───╯                            ",
				23: "        ────────────────────────────────────────────────────────────────        ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := renderRows(t, 80, 24, tt.st)

			for y, want := range tt.wants {
				assert.Equal(t, want, got[y], "row %d", y)
			}
		})
	}
}
