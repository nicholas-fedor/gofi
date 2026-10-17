// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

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

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// plainTerm is a terminal outside tmux.
var plainTerm = graphics.Terminal{Tmux: false, Hidden: false}

// collect hands a message to the model and runs every command it starts, as landing does, and
// returns what the commands wrote to the terminal.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - msg: the message.
//
// Returns:
//   - string: the sequences the commands wrote, in order.
func collect(t *testing.T, m *Model, msg tea.Msg) string {
	t.Helper()

	var written strings.Builder

	_, cmd := m.Update(msg)
	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.RawMsg:
			text, ok := msg.Msg.(string)
			require.True(t, ok)
			written.WriteString(text)
		default:
			_, follow := m.Update(msg)
			queue = append(queue, follow)
		}
	}

	return written.String()
}

// kittyModel returns a model that draws covers with kitty graphics in truecolor, its terminal
// having answered the probe with a 10 by 20 pixel cell.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model, 120 by 36 cells.
func kittyModel(t *testing.T) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := NewModel(t.Context(), mocks.NewMockControls(t), &Options{
		Sources: []Source{coverSource(t, coverAlbums(0))}, Themes: themes, Theme: "gofi", Appearance: "dark",
		Log: zerolog.Nop(), Covers: knownCovers(), CoverArt: "kitty",
	})

	m.Update(tea.EnvMsg{})
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.Update(uv.PrimaryDeviceAttributesEvent{62})
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	return m
}

// TestImagePoolWide covers 24-bit IDs: each new, never one in use, starting again from the
// first after a run, freed or dropped IDs leaving the pool, only the dropped ones deleted, and
// none once every ID of the run is in use.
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

// TestImagePoolNarrow covers 8-bit IDs: from 16 up, the lowest free first, and none once all
// 240 are in use.
func TestImagePoolNarrow(t *testing.T) {
	t.Parallel()

	p := newImagePool()

	assert.Equal(t, graphics.ID(narrowFirst), p.take(art.ANSI256))
	assert.Equal(t, graphics.ID(narrowFirst+1), p.take(art.ANSI256))

	p.free(narrowFirst)
	assert.Equal(t, graphics.ID(narrowFirst), p.take(art.ANSI256), "a freed ID is taken again")

	for range narrowLast - narrowFirst - 1 {
		require.NotZero(t, p.take(art.ANSI256))
	}

	assert.Zero(t, p.take(art.ANSI256), "every 8-bit ID is in use")
	assert.GreaterOrEqual(t, p.take(art.TrueColor), graphics.ID(wideFloor))
}

// TestImagePoolFarewell covers quitting: every ID in use is deleted, loading or uploaded.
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

// TestPaintCover covers drawing a loaded cover: half-block cells for blocks, for kitty graphics
// a picture of the tile's size in pixels, uploaded under the tile's ID, with the ID as the
// placeholders' ink, and for sixel a picture a whole number of sixel bands tall.
func TestPaintCover(t *testing.T) {
	t.Parallel()

	blocks := memoKey(1)

	tile, upload, err := paintCover(quadrants(), &blocks, 0, plainTerm)
	require.NoError(t, err)
	assert.Equal(t, cellTile(art.Render(quadrants(), artWidth, artRows, art.TrueColor, blocks.bg)), tile)
	assert.Empty(t, upload)

	kitty := memoKey(2)
	kitty.protocol, kitty.cell = graphics.Kitty, graphics.Size{Width: 10, Height: 20}

	tile, upload, err = paintCover(quadrants(), &kitty, 0x123456, plainTerm)
	require.NoError(t, err)
	assert.Equal(t, &artTile{ink: graphics.ID(0x123456), cells: nil, size: playerTile(), image: 0x123456}, tile)
	assert.True(t, strings.HasPrefix(upload, "\x1b_G"), "%.40q", upload)
	assert.Contains(t, upload, "a=T")
	assert.Contains(t, upload, "i=1193046")
	assert.Contains(t, upload, "c=8,r=4")

	sixel := memoKey(3)
	sixel.protocol, sixel.cell = graphics.Sixel, graphics.Size{Width: 10, Height: 19}

	tile, upload, err = paintCover(quadrants(), &sixel, 0, plainTerm)
	require.NoError(t, err)
	assert.Empty(t, upload)
	assert.True(t, strings.HasPrefix(tile.sixel, "\x1bP0;1q\"1;1;80;72"), "8x4 cells of 10x19, %.30q", tile.sixel)
}

// TestInkOf covers the placeholders' ink: the ID's own color in truecolor, and a palette color
// on a screen of 256 colors.
func TestInkOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, graphics.ID(0x123456), inkOf(0x123456, art.TrueColor))
	assert.Equal(t, ansi.IndexedColor(42), inkOf(42, art.ANSI256))
}

// TestKittyCovers covers a cover drawn with kitty graphics through the model: the load uploads
// the picture once, the tile draws its placeholders in the ID's ink over the placeholder's
// background, a cell size that changes draws the cover again at the new size, and quitting
// deletes every image.
func TestKittyCovers(t *testing.T) {
	t.Parallel()

	m := kittyModel(t)

	upload := collect(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.Contains(t, upload, "a=T")

	key, ok := m.view.artwork.key(sources.LocalKey, coverRef, playerTile(), m.palette.Theme.Color(theme.Surface))
	require.True(t, ok)
	assert.Equal(t, graphics.Size{Width: 10, Height: 20}, key.cell)

	tile, ok := m.view.artwork.memo.get(key)
	require.True(t, ok)
	require.NotNil(t, tile)
	require.NotZero(t, tile.image)

	cv := m.frame()
	assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, playerArtCol, playerArtRow))
	assert.Equal(t, graphics.Placeholder(3, 7), textAt(t, cv, playerArtCol+7, playerArtRow+3))
	assert.Equal(t, tile.ink, cv.StyleAt(playerArtCol, playerArtRow).FG)
	assert.Equal(t, m.palette.Theme.Color(theme.ArtPlaceholder), cv.StyleAt(playerArtCol, playerArtRow).BG)

	assert.Empty(t, collect(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef))), "an uploaded cover is not sent again")

	again := collect(t, m, tea.WindowSizeMsg{Width: 121, Height: 36})
	assert.Equal(t, graphics.CellQuery, again, "a resize asks the cell size again")

	assert.Contains(t, collect(t, m, uv.CellSizeEvent{Width: 12, Height: 24}), "a=T", "the new size is drawn")

	bye := m.Farewell()
	assert.Contains(t, bye, graphics.Delete(tile.image, plainTerm))
	assert.Empty(t, m.Farewell(), "every image is deleted once")
}

// TestKittyEviction covers the memo dropping a kitty graphics tile: the next update deletes its
// image from the terminal.
func TestKittyEviction(t *testing.T) {
	t.Parallel()

	m := kittyModel(t)

	collect(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))

	key, ok := m.view.artwork.key(sources.LocalKey, coverRef, playerTile(), m.palette.Theme.Color(theme.Surface))
	require.True(t, ok)

	tile, _ := m.view.artwork.memo.get(key)
	require.NotNil(t, tile)

	m.view.artwork.memo.limit = 0
	m.view.artwork.memo.trim()

	cmd := m.view.artwork.release()
	require.NotNil(t, cmd)

	raw, ok := cmd().(tea.RawMsg)
	require.True(t, ok)
	assert.Equal(t, graphics.Delete(tile.image, plainTerm), raw.Msg)
	assert.Nil(t, m.view.artwork.release(), "an image is deleted once")
}
