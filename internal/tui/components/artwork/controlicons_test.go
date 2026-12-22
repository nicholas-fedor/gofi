// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"fmt"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// iconArt returns covers in truecolor for a screen that draws pictures with a protocol, without any
// album covers.
//
// Parameters:
//   - t: the test.
//   - protocol: how the screen draws pictures.
//
// Returns:
//   - *Artwork: the covers.
func iconArt(t *testing.T, protocol graphics.Protocol) *Artwork {
	t.Helper()

	a := newArt(t, nil)
	a.gfx.protocol = protocol

	_, ok := a.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	require.True(t, ok)

	return a
}

// TestDrawControlIconsKitty covers the icons on a kitty graphics screen:
//   - each icon is drawn in each ink on each panel under an ID of its own and is two cells wide.
//   - the pictures are in use only once the program has written their images, and are not drawn
//     again while their images are being written or they are in use.
//   - a change of what the pictures are drawn for draws them again, and gives the old IDs back once
//     the new pictures are in use.
//   - pictures the screen stopped waiting for give their IDs back.
func TestDrawControlIconsKitty(t *testing.T) {
	t.Parallel()

	a := iconArt(t, graphics.Kitty)
	th := gofiTheme(t)

	draw := a.DrawControlIcons(th)
	require.NotNil(t, draw)
	assert.Empty(t, a.icons.tiles, "no picture is in use before its image is written")
	assert.Nil(t, a.DrawControlIcons(th), "pictures on their way are not drawn again")

	raw, isRaw := draw().(tea.RawMsg)
	require.True(t, isRaw)
	assert.Contains(t, fmt.Sprint(raw.Msg), "\x1b_G", "the program writes the images' sequences")

	_, taken := a.Update(raw)
	require.True(t, taken)

	tiles := a.icons.tiles
	require.NotEmpty(t, tiles)

	for key, tile := range tiles {
		assert.NotZero(t, tile.image, "%v", key)
		assert.Equal(t, controlIconTile, tile.size)
	}

	accent, _ := th.RGB(theme.Accent)
	surface, _ := th.RGB(theme.Surface)

	for _, shape := range []icon.Shape{icon.Shuffle, icon.Repeat, icon.RepeatOne} {
		assert.NotNil(t, tiles[controlIconKey{shape: shape, ink: accent, bg: surface}], "shape %d", shape)
		assert.NotNil(t, a.Icons().Tile(shape, accent, surface), "shape %d", shape)
	}

	assert.Nil(t, a.DrawControlIcons(th), "the same screen draws nothing again")

	old := map[graphics.ID]bool{}
	for _, tile := range tiles {
		old[tile.image] = true
	}

	a.profile = render.ANSI256

	stale := a.DrawControlIcons(th)
	require.NotNil(t, stale)

	a.profile = render.TrueColor
	a.icons.made.profile = 0

	again := a.DrawControlIcons(th)
	require.NotNil(t, again)

	for id := range old {
		assert.True(t, a.images.live[id], "image %d is drawn until the new pictures are in use", id)
	}

	left, _ := stale().(tea.RawMsg)
	_, taken = a.Update(left)
	require.True(t, taken)

	sent, _ := left.Msg.(iconsUpload)
	for _, tile := range sent.icons.tiles {
		assert.False(t, a.images.live[tile.image], "pictures the screen stopped waiting for give their IDs back")
	}

	assert.Len(t, a.icons.tiles, len(tiles), "and leave the pictures in use alone")

	_, taken = a.Update(again())
	require.True(t, taken)
	assert.Len(t, a.icons.tiles, len(tiles))

	for id := range old {
		assert.False(t, a.images.live[id], "image %d is given back", id)
	}
}

// TestDrawControlIconsSixel covers the icons on a sixel screen, where every picture is a sixel
// image of its own, with no image ID, and gofi uploads nothing.
func TestDrawControlIconsSixel(t *testing.T) {
	t.Parallel()

	a := iconArt(t, graphics.Sixel)

	assert.Nil(t, a.DrawControlIcons(gofiTheme(t)), "sixel uploads nothing")
	require.NotEmpty(t, a.icons.tiles)

	for key, tile := range a.icons.tiles {
		assert.Zero(t, tile.image, "%v", key)
		assert.NotEmpty(t, tile.painted, "%v", key)
	}
}

// TestDrawControlIconsWithoutPictures covers screens the icons keep their glyphs on:
//   - one drawn in half blocks.
//   - one in the Terminal theme, whose colors the terminal sets.
//   - no covers, or no theme yet at all.
func TestDrawControlIconsWithoutPictures(t *testing.T) {
	t.Parallel()

	blocks := iconArt(t, graphics.Blocks)
	assert.Nil(t, blocks.DrawControlIcons(gofiTheme(t)))
	assert.Empty(t, blocks.icons.tiles)

	themes, err := theme.Builtin()
	require.NoError(t, err)

	terminal, err := theme.Resolve(themes, theme.Terminal().ID, theme.Dark)
	require.NoError(t, err)

	kitty := iconArt(t, graphics.Kitty)
	assert.Nil(t, kitty.DrawControlIcons(terminal))
	assert.Empty(t, kitty.icons.tiles)

	var none *Artwork

	assert.Nil(t, none.DrawControlIcons(gofiTheme(t)))
	assert.Nil(t, kitty.DrawControlIcons(nil))
}

// TestControlIconTile covers looking up a picture. The lookup finds none without icons, for a color
// the terminal sets, or for a color no picture was drawn in.
func TestControlIconTile(t *testing.T) {
	t.Parallel()

	ink := color.RGBA{R: 1, G: 2, B: 3, A: 0xff}

	var none *ControlIcons
	assert.Nil(t, none.Tile(icon.Shuffle, ink, ink))

	icons := &ControlIcons{tiles: map[controlIconKey]*Tile{{shape: icon.Shuffle, ink: ink, bg: ink}: {}}, made: controlIconsFor{}}
	assert.NotNil(t, icons.Tile(icon.Shuffle, ink, ink))
	assert.Nil(t, icons.Tile(icon.Repeat, ink, ink))
	assert.Nil(t, icons.Tile(icon.Shuffle, ansi.BasicColor(4), ink))
	assert.Nil(t, icons.Tile(icon.Shuffle, ink, nil))

	var covers *Artwork

	assert.Nil(t, covers.Icons())
}
