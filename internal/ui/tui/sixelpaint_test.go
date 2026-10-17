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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// sixelModel returns a model that draws covers as sixel in truecolor, its terminal having
// answered the probe with a 10 by 20 pixel cell.
//
// Parameters:
//   - t: the test.
//   - mouse: whether the model takes the mouse.
//
// Returns:
//   - *Model: the model, 120 by 36 cells.
func sixelModel(t *testing.T, mouse bool) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := NewModel(t.Context(), mocks.NewMockControls(t), &Options{
		Sources: []Source{coverSource(t, coverAlbums(0))}, Themes: themes, Theme: "gofi", Appearance: "dark",
		Log: zerolog.Nop(), Covers: knownCovers(), CoverArt: "sixel", Mouse: mouse,
	})

	m.Update(tea.EnvMsg{})
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.Update(uv.PrimaryDeviceAttributesEvent{62, 4})
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	return m
}

// paintOf runs a scheduled paint and returns what it draws.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - string: the sequences the paint writes, or "" when it draws nothing.
func paintOf(t *testing.T, m *Model) string {
	t.Helper()

	_, cmd := m.Update(sixelPaintMsg{gen: m.sixel.gen})
	if cmd == nil {
		return ""
	}

	var written strings.Builder

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.RawMsg:
			text, isText := msg.Msg.(string)
			require.True(t, isText)
			written.WriteString(text)
		default:
			// Other commands draw nothing.
		}
	}

	return written.String()
}

// TestSixelCovers covers a cover drawn as sixel through the model: the player's tile reserves
// its cells and places the image, beside the player's shuffle and repeat icons, a paint draws it
// at the tile's cell after the frame, the same frame again paints nothing, and a resize paints
// again, since the screen is redrawn whole.
func TestSixelCovers(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, false)

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))

	cv := m.frame()
	assert.Equal(t, sixelBlank, textAt(t, cv, playerArtCol, playerArtRow))
	require.Len(t, m.sixel.shown, 3, "the cover, then the shuffle and repeat icons")
	assert.Equal(t, canvas.Picture{
		Tag: m.sixel.shown[0].Tag, Col: playerArtCol, Row: playerArtRow, Width: artWidth, Height: artRows,
	}, m.sixel.shown[0])

	for i, col := range []int{48, 69} {
		icon := m.sixel.shown[1+i]
		assert.Equal(t, canvas.Picture{Tag: icon.Tag, Col: col, Row: 32, Width: modeIconWidth, Height: 1}, icon)
	}

	paint := paintOf(t, m)
	at := "\x1b7" + ansi.CursorPosition(playerArtCol+1, playerArtRow+1) + "\x1bP0;1q\"1;1;80;78"
	assert.True(t, strings.HasPrefix(paint, at), "8x4 cells of 10x20, %.40q", paint)
	assert.True(t, strings.HasSuffix(paint, "\x1b8"))

	m.Update(stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	assert.Nil(t, m.planSixels(nil), "the same frame plans nothing")

	gen := m.sixel.gen
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	assert.Greater(t, m.sixel.gen, gen, "a resize plans a paint")
}

// TestSixelStalePaint covers a paint that a later one replaced drawing nothing, and the paint of
// a frame that places no image being dropped.
func TestSixelStalePaint(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, false)

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.NotEmpty(t, m.sixel.shown)

	assert.Nil(t, m.paintSixels(sixelPaintMsg{gen: m.sixel.gen - 1}), "a stale paint")

	m.sixel.shown = nil
	assert.Nil(t, m.planSixels(nil), "a frame without images plans no paint")
	assert.Nil(t, m.paintSixels(sixelPaintMsg{gen: m.sixel.gen}), "nothing to draw")
}

// TestSixelCovered covers the help overlay over the Albums grid: the frame leaves out the covers
// the overlay lies over, so no paint draws them over it, and they come back once it closes.
func TestSixelCovered(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, true)

	landing(t, m, keyRune('2'))
	landing(t, m, keyRune('v'))
	require.NotEmpty(t, m.sixel.shown, "the grid's covers")
	require.NotNil(t, m.pointer.zones, "the mouse's zones are kept too")

	shown := len(m.sixel.shown)

	landing(t, m, keyRune('?'))
	assert.Less(t, len(m.sixel.shown), shown, "the covers under the overlay")

	landing(t, m, keyRune('?'))
	assert.Len(t, m.sixel.shown, shown)
}

// TestSixelSignature covers what a paint is planned for: nothing for no image, and otherwise
// the screen and each image's place and tile.
func TestSixelSignature(t *testing.T) {
	t.Parallel()

	p := newSixelPainter()
	assert.Empty(t, p.signature())

	tile := &artTile{ink: nil, sixel: "<s>", cells: nil, size: playerTile(), image: 0}
	p.shown = []canvas.Picture{{Tag: tile, Col: 2, Row: 4, Width: 8, Height: 4}}

	first := p.signature()
	p.epoch++
	assert.NotEqual(t, first, p.signature(), "another screen")
	assert.Contains(t, p.signature(), ";2,4,8,4,")
}

// TestPlaceSixelCut covers a sixel tile in an area too small for it: the placeholder stays and
// nothing is placed, since the image cannot be cut.
func TestPlaceSixelCut(t *testing.T) {
	t.Parallel()

	plain := canvas.Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}
	cv := canvas.New(10, 6, plain)
	tile := &artTile{ink: nil, sixel: "<s>", cells: nil, size: tileSize{cols: 4, rows: 2}, image: 0}

	drawArtTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 3, Height: 2}, tile)
	assert.Empty(t, cv.Pictures())
	assert.Equal(t, " ", textAt(t, cv, 1, 1))

	drawArtTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 4, Height: 2}, tile)
	assert.Len(t, cv.Pictures(), 1)
	assert.Equal(t, sixelBlank, textAt(t, cv, 4, 2))
}
