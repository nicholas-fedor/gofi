// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"context"
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// The Albums grid on the 120x36 boards.
const (
	// gridAlbums is how many albums the grid's library holds, enough for many screens of cards.
	gridAlbums = 600
	// gridBarCol is the column of the grid's scrollbar.
	gridBarCol = 118
	// gridBarTop is the scrollbar's first row, where its thumb rests while the grid shows its first
	// cards.
	gridBarTop = 4
	// gridBarEnd is a row near the end of the scrollbar's track.
	gridBarEnd = 26
	// gridWheelCol is the column of a cell over the grid's cards.
	gridWheelCol = 60
	// gridWheelRow is the row of that cell.
	gridWheelRow = 15
)

// coverCells counts the cells of the main panel that show the fixture cover's color.
//
// Parameters:
//   - t: the test.
//   - tui: the terminal.
//   - cover: the color of every fixture cover.
//
// Returns:
//   - int: the cells.
func coverCells(t *testing.T, tui *harness.TUI, cover color.Color) int {
	t.Helper()

	// The rows below hold the player, whose cover is none of the grid's.
	const playerRows = 6

	cells := 0

	for row := range suite.FullHeight - playerRows {
		for col := range suite.FullWidth {
			if suite.SameColor(suite.BackgroundAt(t, tui, col, row), cover) {
				cells++
			}
		}
	}

	return cells
}

// TestGridCoversAfterScroll covers the Albums grid away from its cursor. After its scrollbar is
// dragged far down the track, and after the wheel scrolls it on, every card in view loads and
// shows its cover with no key press or click on a card.
func TestGridCoversAfterScroll(t *testing.T) {
	t.Parallel()

	cover := color.RGBA{R: 0xE0, G: 0x11, B: 0x5F, A: 0xFF}

	albums := make([]fixture.Album, 0, gridAlbums)
	for i := range gridAlbums {
		albums = append(albums, fixture.Album{
			Title: fmt.Sprintf("Album %03d", i), Artist: fmt.Sprintf("Artist %02d", i%30), Year: 1990 + i%30, Plays: 0,
			Tracks: []fixture.Track{{Title: "One", Length: time.Second}},
		})
	}

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedCoverLibrary(ctx, sb, albums, cover)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: nil, Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Albums 600", suite.StartTimeout)

	tui.Press("v")

	var full int

	require.Eventually(t, func() bool {
		cells := coverCells(t, tui, cover)
		settled := cells > 0 && cells == full
		full = cells

		return settled
	}, suite.ScreenTimeout, 200*time.Millisecond, "the first screen of cards shows its covers")

	require.NoError(t, tui.Term().Drag(gridBarCol, gridBarTop, gridBarCol, gridBarEnd))
	require.Eventually(t, func() bool { return coverCells(t, tui, cover) == full }, suite.ScreenTimeout,
		50*time.Millisecond, "the cards under the dragged scrollbar show their covers")

	for range 12 {
		tui.WheelDown(gridWheelCol, gridWheelRow)
	}

	require.Eventually(t, func() bool { return coverCells(t, tui, cover) == full }, suite.ScreenTimeout,
		50*time.Millisecond, "the cards the wheel scrolled to show their covers")
}
