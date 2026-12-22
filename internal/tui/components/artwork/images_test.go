// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// plainTerm is a terminal outside tmux.
var plainTerm = graphics.Terminal{Tmux: false, Hidden: false}

// kittyArt returns covers that draw with kitty graphics in truecolor, for a terminal that answered
// the probe with a 10 by 20 pixel cell.
//
// Parameters:
//   - t: the test.
//   - covers: the loader.
//
// Returns:
//   - *Artwork: the covers.
func kittyArt(t *testing.T, covers CoverLoader) *Artwork {
	t.Helper()

	nop := zerolog.Nop()
	a := New(t.Context(), covers, "kitty", &nop)

	for _, msg := range []tea.Msg{tea.EnvMsg{}, uv.CellSizeEvent{Width: 10, Height: 20}, uv.PrimaryDeviceAttributesEvent{62}} {
		_, ok := a.probe(msg)
		require.True(t, ok)
	}

	_, ok := a.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	require.True(t, ok)
	require.Equal(t, graphics.Kitty, a.Protocol())

	return a
}

// TestImagePoolWide covers 24-bit IDs:
//   - each ID is new and never one in use.
//   - the IDs start again from the first after a run.
//   - freed or dropped IDs leave the pool, and the deletes cover the dropped ones alone.
//   - no ID is handed out once every ID of the run is in use.
func TestImagePoolWide(t *testing.T) {
	t.Parallel()

	p := newImagePool()
	assert.GreaterOrEqual(t, p.first, graphics.ID(wideFloor))
	assert.Less(t, p.first+wideRun, graphics.ID(1<<24), "every ID fits 24 bits")

	a, b := p.takeWide(), p.takeWide()
	assert.Equal(t, p.first, a)
	assert.Equal(t, p.first+1, b)

	p.next = p.first + wideRun - 1
	last := p.takeWide()
	assert.Equal(t, p.first+wideRun-1, last)
	assert.Equal(t, p.first+2, p.takeWide(), "the run starts again, past the IDs in use")

	p.free(a)
	p.drop(b)
	p.drop(b)
	assert.NotContains(t, p.live, a)
	assert.NotContains(t, p.live, b)
	assert.Equal(t, graphics.Delete(b, plainTerm), p.deletes(plainTerm), "only an uploaded image is deleted, once")
	assert.Empty(t, p.deletes(plainTerm))

	for id := p.first; id < p.first+wideRun; id++ {
		p.live[id] = true
	}

	assert.Zero(t, p.takeWide(), "every ID of the run is in use")
}

// TestImagePoolNarrow covers 8-bit IDs, which go from 16 up, the lowest free one first, and of
// which none is handed out once all 240 are in use.
func TestImagePoolNarrow(t *testing.T) {
	t.Parallel()

	p := newImagePool()

	assert.Equal(t, graphics.ID(narrowFirst), p.take(render.ANSI256))
	assert.Equal(t, graphics.ID(narrowFirst+1), p.take(render.ANSI256))

	p.free(narrowFirst)
	assert.Equal(t, graphics.ID(narrowFirst), p.take(render.ANSI256), "a freed ID is taken again")

	for range narrowLast - narrowFirst - 1 {
		require.NotZero(t, p.take(render.ANSI256))
	}

	assert.Zero(t, p.take(render.ANSI256), "every 8-bit ID is in use")
	assert.GreaterOrEqual(t, p.take(render.TrueColor), graphics.ID(wideFloor))
}

// TestImagePoolFarewell covers quitting. Every ID in use is deleted, whether its image is loading
// or uploaded.
func TestImagePoolFarewell(t *testing.T) {
	t.Parallel()

	p := newImagePool()
	ids := []graphics.ID{p.takeWide(), p.takeWide()}

	bye := p.farewell(plainTerm)
	for _, id := range ids {
		assert.Contains(t, bye, graphics.Delete(id, plainTerm))
	}

	assert.Empty(t, p.live)
	assert.Empty(t, p.farewell(plainTerm))
}

// TestPaintCover covers drawing a loaded cover:
//   - blocks draw half-block cells.
//   - kitty graphics draw a picture of the tile's size in pixels, uploaded under the tile's ID,
//     with the ID as the placeholders' ink.
//   - sixel draws a picture a whole number of sixel bands tall.
//   - iTerm2 draws an image sized in the tile's cells.
func TestPaintCover(t *testing.T) {
	t.Parallel()

	blocks := memoKey(1)

	tile, upload, err := paintCover(coverstest.Quadrants(), &blocks, 0, plainTerm)
	require.NoError(t, err)
	assert.Equal(t, cellTile(render.Render(coverstest.Quadrants(), playerSize.Cols, playerSize.Rows, render.TrueColor, blocks.bg)), tile)
	assert.Empty(t, upload)

	kitty := memoKey(2)
	kitty.protocol, kitty.cell = graphics.Kitty, graphics.Size{Width: 10, Height: 20}

	tile, upload, err = paintCover(coverstest.Quadrants(), &kitty, 0x123456, plainTerm)
	require.NoError(t, err)
	assert.Equal(t, &Tile{ink: graphics.ID(0x123456), cells: nil, size: playerSize, image: 0x123456}, tile)
	assert.True(t, strings.HasPrefix(upload, "\x1b_G"), "%.40q", upload)
	assert.Contains(t, upload, "a=T")
	assert.Contains(t, upload, "i=1193046")
	assert.Contains(t, upload, "c=8,r=4")

	sixel := memoKey(3)
	sixel.protocol, sixel.cell = graphics.Sixel, graphics.Size{Width: 10, Height: 19}

	tile, upload, err = paintCover(coverstest.Quadrants(), &sixel, 0, plainTerm)
	require.NoError(t, err)
	assert.Empty(t, upload)
	assert.True(t, strings.HasPrefix(tile.painted, "\x1bP0;1q\"1;1;80;72"), "8x4 cells of 10x19, %.30q", tile.painted)

	iterm := sixel
	iterm.protocol = graphics.ITerm2

	tile, upload, err = paintCover(coverstest.Quadrants(), &iterm, 0, plainTerm)
	require.NoError(t, err)
	assert.Empty(t, upload)
	assert.Contains(t, tile.Sequence(), "width=8;height=4;", "%.60q", tile.painted)
}

// TestInkOf covers the placeholders' ink, which is the ID's own color in truecolor and a palette
// color on a screen of 256 colors.
func TestInkOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, graphics.ID(0x123456), inkOf(0x123456, render.TrueColor))
	assert.Equal(t, ansi.IndexedColor(42), inkOf(42, render.ANSI256))
}

// TestKittyCovers covers a cover drawn with kitty graphics:
//   - the load uploads the picture once.
//   - the tile draws its placeholders in the ID's ink over the placeholder's background.
//   - a cell size that changes draws the cover again at the new size.
//   - quitting deletes every image.
func TestKittyCovers(t *testing.T) {
	t.Parallel()

	a := kittyArt(t, coverstest.Known())
	th := gofiTheme(t)
	fetcher := localFetcher(sourcemocks.NewMockArtFetcher(t))
	surface := th.Color(theme.Surface)

	upload := collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher))
	require.Contains(t, upload, "a=T")

	key, ok := a.key(source.LocalKey, coverstest.CoverRef, playerSize, surface)
	require.True(t, ok)
	assert.Equal(t, graphics.Size{Width: 10, Height: 20}, key.cell)

	tile, ok := a.memo.get(key)
	require.True(t, ok)
	require.NotNil(t, tile)
	require.NotZero(t, tile.image)

	placeholder := canvas.Style{FG: nil, BG: th.Color(theme.ArtPlaceholder)}
	cv := canvas.New(playerSize.Cols, playerSize.Rows, placeholder)
	DrawTile(cv, &layout.Rect{Col: 0, Row: 0, Width: playerSize.Cols, Height: playerSize.Rows}, a.Cover(
		source.LocalKey, coverstest.CoverRef, playerSize, surface,
	))

	assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, 0, 0))
	assert.Equal(t, graphics.Placeholder(3, 7), textAt(t, cv, 7, 3))
	assert.Equal(t, tile.ink, cv.StyleAt(0, 0).FG)
	assert.Equal(t, th.Color(theme.ArtPlaceholder), cv.StyleAt(0, 0).BG)

	assert.Empty(t, collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher)), "an uploaded cover is not sent again")

	assert.True(t, a.UsesCellSize(), "a resize asks the cell size again")

	_, ok = a.probe(uv.CellSizeEvent{Width: 12, Height: 24})
	require.True(t, ok)
	assert.Contains(t, collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), fetcher)), "a=T", "the new size is drawn")

	bye := a.Farewell()
	assert.Contains(t, bye, graphics.Delete(tile.image, plainTerm))
	assert.Empty(t, a.Farewell(), "every image is deleted once")

	var none *Artwork

	assert.Empty(t, none.Farewell(), "no covers")
}

// TestKittyEviction covers the memo dropping a kitty graphics tile, whose image the next release
// deletes from the terminal.
func TestKittyEviction(t *testing.T) {
	t.Parallel()

	a := kittyArt(t, coverstest.Known())
	th := gofiTheme(t)

	collect(t, a, a.Fetch(th, playerWant(coverstest.CoverRef), localFetcher(sourcemocks.NewMockArtFetcher(t))))

	key, ok := a.key(source.LocalKey, coverstest.CoverRef, playerSize, th.Color(theme.Surface))
	require.True(t, ok)

	tile, _ := a.memo.get(key)
	require.NotNil(t, tile)

	a.memo.limit = 0
	a.memo.trim()

	cmd := a.release()
	require.NotNil(t, cmd)

	raw, ok := cmd().(tea.RawMsg)
	require.True(t, ok)
	assert.Equal(t, graphics.Delete(tile.image, plainTerm), raw.Msg)
	assert.Nil(t, a.release(), "an image is deleted once")
}
