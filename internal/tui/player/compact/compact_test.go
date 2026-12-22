// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package compact

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// shown draws the compact player of an 80x24 window that shows a playback state, and returns the
// canvas.
//
// Parameters:
//   - t: the test.
//   - st: the playback state.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func shown(t *testing.T, st *playback.State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 24, pal.Base)

	Draw(cv, &player.Playing{State: st, Icons: nil, Cover: nil, Source: player.SourceName{}, Mark: "", Cursor: 0}, pal)

	return cv
}

// TestPlayerZones covers the zones the compact player marks its parts with, each carrying what its
// click acts on:
//   - the controls.
//   - the volume.
//   - the progress bar.
//   - the info block.
//   - the next track and the Next label.
func TestPlayerZones(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	compact := shown(t, &st)

	// tests lists a part of the compact player with a cell its zone takes.
	tests := []struct {
		tag      any
		col, row int
	}{
		{tag: transport.ControlZone{Key: "n"}, col: 43, row: 21},
		{tag: transport.ControlZone{Key: keymap.Space}, col: 37, row: 20},
		{tag: transport.FavoriteZone{}, col: 51, row: 21},
		{tag: transport.VolumeZone{}, col: 56, row: 21},
		{tag: player.SeekZone{}, col: 30, row: 23},
		{tag: player.NowViewZone{}, col: 3, row: 20},
		{tag: player.QueueViewZone{}, col: 70, row: 20},
		{tag: player.QueueViewZone{}, col: 74, row: 19},
	}

	for _, tt := range tests {
		zone, found := compact.Zones().At(tt.col, tt.row)
		require.True(t, found, "%#v at %d,%d", tt.tag, tt.col, tt.row)
		assert.Equal(t, tt.tag, zone.Tag, "at %d,%d", tt.col, tt.row)
	}
}

// TestCompactPlayer covers the 80x24 player:
//   - cutting long text before the controls.
//   - hiding the Next block on the last track.
//   - showing the idle hint and an empty bar.
func TestCompactPlayer(t *testing.T) {
	t.Parallel()

	long := designtest.State()
	long.Queue[0].Item.Title = "Dissolved Girl (Extended Version Remastered)"
	long.Queue[0].Item.Album = "Mezzanine (Deluxe Edition Remastered 2019)"
	long.Queue[1].Item.Title = "Man Next Door (Horace Andy Extended Mix Remastered)"

	last := designtest.State()
	last.Current = last.Queue[len(last.Queue)-1].ID

	idle := playback.State{Volume: 1}

	// tests lists a state with the player rows it should draw, keyed by row.
	tests := []struct {
		name  string
		st    *playback.State
		wants map[int]string
	}{
		{
			name: "long text stops two cells before the controls",
			st:   &long,
			wants: map[int]string{
				20: "   Dissolved Girl (Extended Ver…  ╭─────╮  Man Next Door (Horace Andy Extend…   ",
				22: "   Mezzanine (Deluxe Edition Re…  ╰─────╯                    Mezzanine · 1998   ",
			},
		},
		{
			name: "the last track has no Next",
			st:   &last,
			wants: map[int]string{
				19: "── Now playing ─────────────────────────────────────────────────────────────────",
				21: "   Massive Attack         ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻   ☆    ♪ 72%                   ",
			},
		},
		{
			name: "idle shows the hint whole, no volume and an empty bar",
			st:   &idle,
			wants: map[int]string{
				20: "   Nothing playing                ╭─────╮                                       ",
				21: "   Pick something from    ⇄   ▏◀  │  ▶  │  ▶▕  ↻   ☆                            ",
				22: "   your library                   ╰─────╯                                       ",
				23: "        ────────────────────────────────────────────────────────────────        ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := strings.Split(shown(t, tt.st).Plain(), "\n")

			for y, want := range tt.wants {
				assert.Equal(t, want, got[y], "row %d", y)
			}
		})
	}
}
