// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"image/color"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Cells of the 120x36 layout the cover test reads.
const (
	// playerArtCol is the first column of the player's cover.
	playerArtCol = 2
	// playerArtRow is the first row of the player's cover.
	playerArtRow = 31
	// playerArtEndCol is the last column of the player's cover.
	playerArtEndCol = 9
	// playerArtEndRow is the last row of the player's cover.
	playerArtEndRow = 34
	// detailArtCol is the first column of the album detail's cover.
	detailArtCol = 26
	// detailArtRow is the first row of the album detail's cover.
	detailArtRow = 3
)

// coverColor is the color of the seeded album's cover, which no theme draws.
var coverColor = color.RGBA{R: 0xE0, G: 0x11, B: 0x5F, A: 0xFF}

// sameColor reports whether two colors have the same red, green and blue values. The terminal
// default, nil, matches no color.
//
// Parameters:
//   - a: one color, or nil.
//   - b: the other color, or nil.
//
// Returns:
//   - bool: whether they match.
func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return false
	}

	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()

	return ar == br && ag == bg && ab == bb
}

// TestCoverArt covers album covers from a local album whose files embed one, in a truecolor
// terminal at 120x36:
//   - the player's art tile is the art placeholder while nothing plays.
//   - the album detail draws the cover once it opens.
//   - playing the album draws the cover across the player's tile. Every cell has the cover's
//     color as its half block's background.
func TestCoverArt(t *testing.T) {
	t.Parallel()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedCoverLibrary(ctx, sb, []fixture.Album{{
				Title: "Mezzanine", Artist: "Massive Attack", Year: 1998, Plays: 0,
				Tracks: []fixture.Track{{Title: "Angel", Length: time.Minute}},
			}}, coverColor)
		},
		Binary: binary, Passphrase: "", Args: nil, Env: nil, Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	// The startup rescan can redraw the screen after the first frame, so the tile is read once it
	// has its color rather than at the first sight of the album.
	var placeholder color.Color

	require.Eventually(t, func() bool {
		placeholder = backgroundAt(t, tui, playerArtCol, playerArtRow)

		return placeholder != nil
	}, screenTimeout, 20*time.Millisecond, "the art placeholder has a color of its own")
	assert.False(t, sameColor(placeholder, coverColor), "the placeholder shows while nothing plays")

	tui.Press("enter")
	tui.WaitForFunc(t, "the album detail's cover", func(screen []string) bool {
		return terminal.Contains(screen, "gofi › Albums › Mezzanine") &&
			sameColor(backgroundAt(t, tui, detailArtCol, detailArtRow), coverColor)
	}, screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the player's cover", func([]string) bool {
		return sameColor(backgroundAt(t, tui, playerArtCol, playerArtRow), coverColor)
	}, screenTimeout)

	for _, at := range [][2]int{{playerArtCol, playerArtRow}, {playerArtEndCol, playerArtEndRow}} {
		cell, ok := tui.Cell(at[0], at[1])
		require.True(t, ok)
		assert.Equal(t, "▀", cell.Text, "cell %d,%d draws two pixels", at[0], at[1])
		assert.True(t, sameColor(cell.Fg, coverColor), "the upper pixel of cell %d,%d", at[0], at[1])
		assert.True(t, sameColor(cell.Bg, coverColor), "the lower pixel of cell %d,%d", at[0], at[1])
		assert.False(t, sameColor(cell.Bg, placeholder), "cell %d,%d shows the cover, not the placeholder", at[0], at[1])
	}

	assert.False(t, sameColor(backgroundAt(t, tui, playerArtEndCol+1, playerArtRow), coverColor),
		"the cover stays inside its tile")
}
