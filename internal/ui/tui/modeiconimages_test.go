// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/icon"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// The columns and row of the 120x36 player's shuffle and repeat icons, from the boards.
const (
	// shuffleIconCol is the shuffle icon's first column.
	shuffleIconCol = 48
	// repeatIconCol is the repeat icon's first column.
	repeatIconCol = 69
	// modeIconRow is the row of the controls.
	modeIconRow = 32
)

// TestModeIconsKitty covers the icons on a kitty graphics screen: every shape is drawn in each
// ink on each panel under an ID of its own, two cells wide, and the player draws the
// placeholders of the shuffle and repeat pictures where their glyphs were. The same screen draws
// nothing again, and a change of what the pictures are drawn for draws them again, giving the
// old IDs back.
func TestModeIconsKitty(t *testing.T) {
	t.Parallel()

	m := artModel(t, 120, 36, nil, "gofi", coverSource(t, coverAlbums(0)))
	m.view.artwork.gfx.protocol = graphics.Kitty

	truecolor(t, m)

	tiles := m.view.artwork.icons.tiles
	require.NotEmpty(t, tiles)

	for key, tile := range tiles {
		assert.NotZero(t, tile.image, "%v", key)
		assert.Equal(t, modeIconTile, tile.size)
	}

	for _, shape := range []icon.Shape{icon.Shuffle, icon.Repeat, icon.RepeatOne} {
		accent, _ := m.palette.Theme.RGB(theme.Accent)
		surface, _ := m.palette.Theme.RGB(theme.Surface)
		assert.NotNil(t, tiles[modeIconKey{shape: shape, ink: accent, bg: surface}], "shape %d", shape)
	}

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, "")))

	cv := m.frame()
	for _, col := range []int{shuffleIconCol, repeatIconCol} {
		assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, col, modeIconRow), "column %d", col)
		assert.Equal(t, graphics.Placeholder(0, 1), textAt(t, cv, col+1, modeIconRow), "column %d", col+1)
	}

	assert.Nil(t, m.loadModeIcons(), "the same screen draws nothing again")

	old := map[graphics.ID]bool{}
	for _, tile := range tiles {
		old[tile.image] = true
	}

	m.view.artwork.icons.made.profile = 0

	require.NotNil(t, m.loadModeIcons())
	assert.Len(t, m.view.artwork.icons.tiles, len(tiles))

	for id := range old {
		assert.False(t, m.view.artwork.images.live[id], "image %d is given back", id)
	}
}

// TestModeIconsWithoutPictures covers screens the icons keep their glyphs on: one drawn in half
// blocks, and one in the Terminal theme, whose colors the terminal sets.
func TestModeIconsWithoutPictures(t *testing.T) {
	t.Parallel()

	blocks := artModel(t, 120, 36, nil, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, blocks)
	assert.Empty(t, blocks.view.artwork.icons.tiles)

	terminal := artModel(t, 120, 36, nil, "terminal", coverSource(t, coverAlbums(0)))
	terminal.view.artwork.gfx.protocol = graphics.Kitty
	truecolor(t, terminal)
	assert.Empty(t, terminal.view.artwork.icons.tiles)

	landing(t, terminal, stateMsg(playingAlbum(sources.LocalKey, "")))
	assert.Equal(t, style.GlyphShuffle, textAt(t, terminal.frame(), shuffleIconCol, modeIconRow))
}

// TestModeIconTile covers looking up a picture: none without icons, for a color the terminal
// sets, or for colors no picture was drawn in.
func TestModeIconTile(t *testing.T) {
	t.Parallel()

	ink := color.RGBA{R: 1, G: 2, B: 3, A: 0xff}

	var none *modeIcons
	assert.Nil(t, none.tile(icon.Shuffle, ink, ink))

	icons := &modeIcons{tiles: map[modeIconKey]*artTile{{shape: icon.Shuffle, ink: ink, bg: ink}: {}}, made: modeIconsFor{}}
	assert.NotNil(t, icons.tile(icon.Shuffle, ink, ink))
	assert.Nil(t, icons.tile(icon.Repeat, ink, ink))
	assert.Nil(t, icons.tile(icon.Shuffle, ansi.BasicColor(4), ink))
	assert.Nil(t, icons.tile(icon.Shuffle, ink, nil))
	assert.Nil(t, (&view{}).modeIcons())
}
