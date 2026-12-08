// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// errOffline is the failure of a cover that could not be loaded.
var errOffline = errors.New("the server is offline")

// panelColor is the color of a panel the cover tests draw over.
var panelColor = color.RGBA{R: 0x1A, G: 0x1B, B: 0x26, A: 0xFF}

// Tile sizes of the 120x36 boards.
var (
	// cardSize is the size of an album card's cover in the Albums grid.
	cardSize = TileSize{Cols: 16, Rows: 8}
	// nowViewSize is the size of the cover in the Now playing view.
	nowViewSize = TileSize{Cols: 32, Rows: 16}
	// playerSize is the size of the cover in the Now playing panel of the full layout.
	playerSize = TileSize{Cols: 8, Rows: 4}
)

// TestMain points the home and XDG directories at a temporary directory, since the TUI the
// cover tests run opens a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// newArt returns the covers of a TUI that knows nothing of its terminal yet, under the auto
// mode. They log nothing.
//
// Parameters:
//   - t: the test.
//   - covers: the loader, or nil.
//
// Returns:
//   - *Artwork: the covers.
func newArt(t *testing.T, covers CoverLoader) *Artwork {
	t.Helper()

	nop := zerolog.Nop()

	return New(t.Context(), covers, "auto", &nop)
}

// The shared fake loader serves the cover tests.
var _ CoverLoader = (*coverstest.Loader)(nil)

// textAt returns the text of one cell of a frame.
//
// Parameters:
//   - t: the test.
//   - cv: the frame.
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - string: the cell's character.
func textAt(t *testing.T, cv *canvas.Canvas, col, row int) string {
	t.Helper()

	lines := strings.Split(cv.Plain(), "\n")
	require.Less(t, row, len(lines))

	return designtest.CellText(t, lines[row], col)
}

// cellTile returns a tile of half-block cells.
//
// Parameters:
//   - cells: the cells row by row.
//
// Returns:
//   - *Tile: the tile.
func cellTile(cells [][]render.Cell) *Tile {
	size := TileSize{Cols: 0, Rows: len(cells)}
	if len(cells) > 0 {
		size.Cols = len(cells[0])
	}

	return &Tile{ink: nil, cells: cells, size: size, image: 0}
}

// truecolorArt returns covers that load through covers and draw in truecolor.
//
// Parameters:
//   - t: the test.
//   - covers: the loader.
//
// Returns:
//   - *Artwork: the covers.
func truecolorArt(t *testing.T, covers CoverLoader) *Artwork {
	t.Helper()

	a := newArt(t, covers)
	a.depth(colorprofile.TrueColor)
	a.gfx.protocol = graphics.Blocks

	return a
}

// TestArtworkKey covers which tiles draw a cover. A tile draws for an album with a ref over a
// panel of a fixed color, once the terminal's color depth and protocol are known. A tile never
// draws:
//   - without covers or a loader.
//   - without a known depth or protocol.
//   - without an album ref.
//   - over the terminal's own background or one of its 16 colors.
func TestArtworkKey(t *testing.T) {
	t.Parallel()

	drawing := truecolorArt(t, coverstest.Known())
	unknown := newArt(t, coverstest.Known())
	unloaded := truecolorArt(t, nil)
	unprobed := truecolorArt(t, coverstest.Known())
	unprobed.gfx.protocol = 0

	// tests lists each artwork, album and panel color, and whether a tile draws.
	tests := []struct {
		// bg is the panel's color.
		bg color.Color
		// covers is the artwork asked, or nil.
		covers *Artwork
		// name names the case.
		name string
		// album is the album's ref.
		album string
		// ok is whether a tile draws.
		ok bool
	}{
		{name: "drawn", covers: drawing, album: coverstest.CoverRef, bg: panelColor, ok: true},
		{name: "no covers", covers: nil, album: coverstest.CoverRef, bg: panelColor, ok: false},
		{name: "no loader", covers: unloaded, album: coverstest.CoverRef, bg: panelColor, ok: false},
		{name: "no color depth yet", covers: unknown, album: coverstest.CoverRef, bg: panelColor, ok: false},
		{name: "no protocol yet", covers: unprobed, album: coverstest.CoverRef, bg: panelColor, ok: false},
		{name: "no album ref", covers: drawing, album: "", bg: panelColor, ok: false},
		{name: "terminal background", covers: drawing, album: coverstest.CoverRef, bg: nil, ok: false},
		{name: "terminal color", covers: drawing, album: coverstest.CoverRef, bg: ansi.BrightBlack, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key, ok := tt.covers.key(source.LocalKey, tt.album, cardSize, tt.bg)
			assert.Equal(t, tt.ok, ok)
			assert.Nil(t, tt.covers.Cover(source.LocalKey, tt.album, cardSize, tt.bg), "nothing is drawn yet")

			if tt.ok {
				assert.Equal(t, tileKey{
					source: source.LocalKey, album: coverstest.CoverRef, size: cardSize, profile: render.TrueColor, bg: panelColor,
					protocol: graphics.Blocks, cell: graphics.Size{Width: 0, Height: 0},
				}, key)
			}
		})
	}
}

// TestArtworkDepth covers the color depths. Truecolor and 256 colors draw covers in their own
// colors. Fewer colors draw none. A depth that changes starts a new generation that cancels the
// loads in flight. The same depth again changes nothing.
func TestArtworkDepth(t *testing.T) {
	t.Parallel()

	// tests lists each color profile and the depth covers draw in.
	tests := []struct {
		// name names the case.
		name string
		// profile is the terminal's color profile.
		profile colorprofile.Profile
		// want is the depth covers draw in, or 0 for none.
		want render.Profile
	}{
		{name: "truecolor", profile: colorprofile.TrueColor, want: render.TrueColor},
		{name: "256 colors", profile: colorprofile.ANSI256, want: render.ANSI256},
		{name: "16 colors", profile: colorprofile.ANSI, want: 0},
		{name: "no colors", profile: colorprofile.ASCII, want: 0},
		{name: "not a terminal", profile: colorprofile.NoTTY, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newArt(t, coverstest.Known())
			first := a.ctx
			a.pending[memoKey(1)] = loading{cancel: func() {}, serial: 0, sent: false}

			a.depth(tt.profile)
			assert.Equal(t, tt.want, a.profile)

			if tt.want == 0 {
				assert.Equal(t, uint64(1), a.gen, "a depth that draws nothing, as before, changes nothing")

				return
			}

			assert.Equal(t, uint64(2), a.gen)
			require.ErrorIs(t, first.Err(), context.Canceled, "the loads in flight stop")
			assert.Empty(t, a.pending)

			a.depth(tt.profile)
			assert.Equal(t, uint64(2), a.gen, "the same depth again starts nothing")
		})
	}
}

// TestArtworkReattach covers the covers moving to another terminal. The loads in flight stop and
// the probe starts again under the same mode. The depth, the waits and the images go.
func TestArtworkReattach(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, coverstest.Known())
	first, gen := a.ctx, a.gen
	a.pending[memoKey(1)] = loading{cancel: func() {}, serial: 0, sent: false}
	a.gfx.settled, a.gfx.mode = true, graphics.ParseMode("sixel")
	a.waits[coverAlbum{source: "local", album: "a"}] = time.Now()
	a.ShowSixels(sixelPictures())

	a.Reattach()

	require.ErrorIs(t, first.Err(), context.Canceled, "the loads in flight stop")
	assert.Equal(t, gen+1, a.gen)
	assert.Empty(t, a.pending)
	assert.Empty(t, a.waits)
	assert.False(t, a.gfx.settled, "the probe starts again")
	assert.Equal(t, graphics.ParseMode("sixel"), a.gfx.mode)
	assert.Equal(t, render.Profile(0), a.profile)
	assert.Empty(t, a.Farewell(), "no image is left to delete")
	assert.Nil(t, a.PlanSixels(nil), "the sixel painter forgets the terminal before")
}

// TestGraphicsMsgWithoutArtwork covers a TUI drawing no covers leaving the messages, the paints
// and the reattach alone.
func TestGraphicsMsgWithoutArtwork(t *testing.T) {
	t.Parallel()

	var a *Artwork

	_, ok := a.Update(tea.EnvMsg{})
	assert.False(t, ok)

	_, ok = a.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	assert.False(t, ok)

	assert.False(t, a.UsesCellSize(), "no question without covers")
	assert.Nil(t, a.PlanSixels(tea.WindowSizeMsg{Width: 120, Height: 36}), "no paint without covers")
	assert.NotPanics(t, func() {
		a.ShowSixels(sixelPictures())
		a.Reattach()
	}, "nothing to show or forget without covers")
}

// sixelPictures returns a frame's one sixel image, a 2 by 1 cell tile at the top left.
//
// Returns:
//   - []canvas.Picture: the pictures.
func sixelPictures() []canvas.Picture {
	tile := &Tile{ink: nil, sixel: "<s>", cells: nil, size: TileSize{Cols: 2, Rows: 1}, image: 0}

	return []canvas.Picture{{Col: 0, Row: 0, Tag: tile}}
}

// TestSixelStalePaint covers a paint that a later plan replaced drawing nothing, and the paint of
// a frame that no longer places an image being dropped.
//
// The stale paint arrives while the later plan's image shows, so only its generation keeps it
// from drawing.
func TestSixelStalePaint(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a := newArt(t, nil)

		a.ShowSixels(sixelPictures())
		plan := a.PlanSixels(nil)
		require.NotNil(t, plan, "a frame with an image plans a paint")

		stale := plan()

		moved := sixelPictures()
		moved[0].Col = 2

		a.ShowSixels(moved)
		plan = a.PlanSixels(nil)
		require.NotNil(t, plan, "a frame that places its image elsewhere plans another paint")

		cmd, ok := a.Update(stale)
		assert.True(t, ok, "the covers take their paint")
		assert.Nil(t, cmd, "a stale paint")

		due := plan()

		a.ShowSixels(nil)

		cmd, ok = a.Update(due)
		assert.True(t, ok)
		assert.Nil(t, cmd, "nothing to draw")
		assert.Nil(t, a.PlanSixels(nil), "a frame without images plans no paint")
	})
}

// TestPlanSixelsAfterResize covers a resize painting the same images again, since it redraws the
// screen whole, while the same frame again paints nothing.
//
// The paint draws the image.
func TestPlanSixelsAfterResize(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a := newArt(t, nil)

		a.ShowSixels(sixelPictures())
		require.NotNil(t, a.PlanSixels(nil))

		assert.Nil(t, a.PlanSixels(nil), "the same frame again")

		again := a.PlanSixels(tea.WindowSizeMsg{Width: 120, Height: 36})
		require.NotNil(t, again, "a resize paints again")

		paint, ok := a.Update(again())
		assert.True(t, ok)
		assert.NotNil(t, paint, "the paint draws the image")
	})
}

// TestArtworkFollow covers the theme: a new theme starts a new generation, and the same theme
// again does not.
func TestArtworkFollow(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(themes), 2)

	a := truecolorArt(t, coverstest.Known())
	gen := a.gen

	a.follow(themes[0])
	assert.Equal(t, gen+1, a.gen)

	a.follow(themes[0])
	assert.Equal(t, gen+1, a.gen, "the same theme starts nothing")

	a.follow(themes[1])
	assert.Equal(t, gen+2, a.gen)
}

// TestArtworkPlaying covers the current entry's tile: the tile of its album once drawn, and none
// without a current entry.
func TestArtworkPlaying(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, coverstest.Known())
	st := coverstest.Playing(source.LocalKey, coverstest.CoverRef)
	key, ok := a.key(source.LocalKey, coverstest.CoverRef, playerSize, panelColor)
	require.True(t, ok)

	assert.Nil(t, a.Playing(&st, playerSize, panelColor), "nothing is drawn before the cover loads")

	a.memo.put(key, oneCell(panelColor))
	assert.Equal(t, oneCell(panelColor), a.Playing(&st, playerSize, panelColor))

	idle := playback.State{}
	assert.Nil(t, a.Playing(&idle, playerSize, panelColor))
}

// TestTake covers the covers' messages:
//   - the color depth.
//   - a landed tile.
//   - a failure, which is logged.
//   - an album without a cover, which is not logged.
//   - other messages, which are left to the rest of the TUI.
func TestTake(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	logger := zerolog.New(&logs).Level(zerolog.DebugLevel)
	a := New(t.Context(), coverstest.Known(), "auto", &logger)

	assert.True(t, taken(a.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})))
	assert.Equal(t, render.TrueColor, a.profile)

	gen := a.gen

	awaited(a, memoKey(1))
	awaited(a, memoKey(2))

	assert.True(t, taken(a.Update(coverMsg{err: source.ErrNoArt, tile: nil, upload: "", key: memoKey(1), gen: gen, image: 0})))
	assert.Empty(t, logs.String(), "an album without a cover is not a failure")

	assert.True(t, taken(a.Update(coverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(2), gen: gen, image: 0})))
	assert.Contains(t, logs.String(), "could not load a cover")
	assert.Contains(t, logs.String(), errOffline.Error())

	logs.Reset()

	assert.True(t, taken(a.Update(coverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(3), gen: gen - 1, image: 0})))
	assert.Empty(t, logs.String(), "a stale failure is dropped unlogged")

	assert.False(t, taken(a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})))
}

// TestLoads covers which artwork loads covers: one with a loader, and neither one without nor a
// nil artwork.
func TestLoads(t *testing.T) {
	t.Parallel()

	var none *Artwork

	assert.True(t, newArt(t, coverstest.Known()).Loads())
	assert.False(t, newArt(t, nil).Loads())
	assert.False(t, none.Loads())
	assert.Nil(t, none.Playing(&playback.State{}, playerSize, panelColor))
}

// taken returns whether a cover message was taken in, leaving out the command it started.
//
// Parameters:
//   - cmd: the command, ignored.
//   - ok: whether the message was taken in.
//
// Returns:
//   - bool: ok.
func taken(_ tea.Cmd, ok bool) bool {
	return ok
}
