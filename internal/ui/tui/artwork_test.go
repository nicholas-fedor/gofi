// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// errOffline is the failure of a cover that could not be loaded.
var errOffline = errors.New("the server is offline")

// panelColor is the color of a panel the cover tests draw over.
var panelColor = color.RGBA{R: 0x1A, G: 0x1B, B: 0x26, A: 0xFF}

// truecolorArt returns covers that load through covers and draw in truecolor.
//
// Parameters:
//   - t: the test.
//   - covers: the loader.
//
// Returns:
//   - *artwork: the covers.
func truecolorArt(t *testing.T, covers CoverLoader) *artwork {
	t.Helper()

	a := newArtwork(t.Context(), covers)
	a.depth(colorprofile.TrueColor)
	a.gfx.protocol = graphics.Blocks

	return a
}

// TestArtworkKey covers which tiles draw a cover: an album with a ref over a panel of a fixed
// color, once the terminal's color depth and protocol are known, and never without covers, a
// loader, a known depth or protocol, an album ref, or over the terminal's own background or one
// of its 16 colors.
func TestArtworkKey(t *testing.T) {
	t.Parallel()

	drawing := truecolorArt(t, knownCovers())
	unknown := newArtwork(t.Context(), knownCovers())
	unloaded := truecolorArt(t, nil)
	unprobed := truecolorArt(t, knownCovers())
	unprobed.gfx.protocol = 0

	// tests lists each artwork, album and panel color, and whether a tile draws.
	tests := []struct {
		// bg is the panel's color.
		bg color.Color
		// covers is the artwork asked, or nil.
		covers *artwork
		// name names the case.
		name string
		// album is the album's ref.
		album string
		// ok is whether a tile draws.
		ok bool
	}{
		{name: "drawn", covers: drawing, album: coverRef, bg: panelColor, ok: true},
		{name: "no covers", covers: nil, album: coverRef, bg: panelColor, ok: false},
		{name: "no loader", covers: unloaded, album: coverRef, bg: panelColor, ok: false},
		{name: "no color depth yet", covers: unknown, album: coverRef, bg: panelColor, ok: false},
		{name: "no protocol yet", covers: unprobed, album: coverRef, bg: panelColor, ok: false},
		{name: "no album ref", covers: drawing, album: "", bg: panelColor, ok: false},
		{name: "terminal background", covers: drawing, album: coverRef, bg: nil, ok: false},
		{name: "terminal color", covers: drawing, album: coverRef, bg: ansi.BrightBlack, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key, ok := tt.covers.key(local.Name, tt.album, cardTile(), tt.bg)
			assert.Equal(t, tt.ok, ok)
			assert.Nil(t, tt.covers.tile(local.Name, tt.album, cardTile(), tt.bg), "nothing is drawn yet")

			if tt.ok {
				assert.Equal(t, tileKey{
					source: local.Name, album: coverRef, size: cardTile(), profile: art.TrueColor, bg: panelColor,
					protocol: graphics.Blocks, cell: graphics.Size{Width: 0, Height: 0},
				}, key)
			}
		})
	}
}

// TestArtworkDepth covers the color depths: truecolor and 256 colors draw covers in their own
// colors, fewer colors draw none, and a depth that changes starts a new generation that cancels
// the loads in flight, while the same depth again changes nothing.
func TestArtworkDepth(t *testing.T) {
	t.Parallel()

	// tests lists each color profile and the depth covers draw in.
	tests := []struct {
		// name names the case.
		name string
		// profile is the terminal's color profile.
		profile colorprofile.Profile
		// want is the depth covers draw in, or 0 for none.
		want art.Profile
	}{
		{name: "truecolor", profile: colorprofile.TrueColor, want: art.TrueColor},
		{name: "256 colors", profile: colorprofile.ANSI256, want: art.ANSI256},
		{name: "16 colors", profile: colorprofile.ANSI, want: 0},
		{name: "no colors", profile: colorprofile.ASCII, want: 0},
		{name: "not a terminal", profile: colorprofile.NoTTY, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newArtwork(t.Context(), knownCovers())
			first := a.ctx
			a.pending[memoKey(1)] = true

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

// TestArtworkFollow covers the theme: a new theme starts a new generation, and the same theme
// again does not.
func TestArtworkFollow(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(themes), 2)

	a := truecolorArt(t, knownCovers())
	gen := a.gen

	a.follow(themes[0])
	assert.Equal(t, gen+1, a.gen)

	a.follow(themes[0])
	assert.Equal(t, gen+1, a.gen, "the same theme starts nothing")

	a.follow(themes[1])
	assert.Equal(t, gen+2, a.gen)
}

// TestArtworkLoad covers a load: it marks its tile in flight, loads the cover from the album's
// source under the generation's context, and draws it at the tile's size, in its depth and over
// its panel's color, and a failed load draws nothing.
func TestArtworkLoad(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	a := truecolorArt(t, covers)
	src := sourcemocks.NewMockArtFetcher(t)
	key, ok := a.key(local.Name, coverRef, nowViewTile(), panelColor)
	require.True(t, ok)

	cmd := a.load(key, src)
	assert.True(t, a.pending[key])

	msg, isCover := cmd().(coverMsg)
	require.True(t, isCover)
	require.NoError(t, msg.err)
	assert.Equal(t, key, msg.key)
	assert.Equal(t, a.gen, msg.gen)
	assert.Equal(t, cellTile(art.Render(quadrants(), nowViewArtWidth, nowViewArtHeight, art.TrueColor, panelColor)),
		msg.tile)
	assert.Empty(t, msg.upload)
	assert.Zero(t, msg.image)
	assert.Equal(t, []string{"local/" + coverRef}, covers.loads)
	assert.Equal(t, []sources.ArtFetcher{src}, covers.srcs)

	covers.err = errOffline

	msg, isCover = a.load(key, src)().(coverMsg)
	require.True(t, isCover)
	require.ErrorIs(t, msg.err, errOffline)
	assert.Nil(t, msg.tile)

	stale := a.load(key, src)
	a.bump()

	msg, isCover = stale().(coverMsg)
	require.True(t, isCover)
	require.ErrorIs(t, msg.err, context.Canceled, "a new generation cancels the loads in flight")
}

// TestArtworkLand covers landing tiles: a tile of the current generation is kept and leaves the
// loads in flight, an album without a cover is kept as none so it is not loaded again, a load
// that failed for another reason keeps nothing and waits coverRetryWait for the album, and a
// tile of an older generation, drawn for colors the screen has left, is dropped.
func TestArtworkLand(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, knownCovers())
	drawn := memoKey(1)
	tile := oneCell(panelColor)

	a.pending[drawn] = true

	assert.True(t, taken(a.land(&coverMsg{err: nil, tile: tile, upload: "", key: drawn, gen: a.gen, image: 0})))
	assert.NotContains(t, a.pending, drawn)

	kept, ok := a.memo.get(drawn)
	require.True(t, ok)
	assert.Equal(t, tile, kept)

	bare := memoKey(2)

	assert.True(t, taken(a.land(&coverMsg{err: sources.ErrNoArt, tile: nil, upload: "", key: bare, gen: a.gen, image: 0})))

	_, ok = a.memo.get(bare)
	assert.True(t, ok, "an album without a cover is not asked again")
	assert.False(t, a.waiting(bare))

	clock := time.Unix(1_000, 0)
	a.now = func() time.Time { return clock }
	failed := memoKey(4)

	assert.True(t, taken(a.land(&coverMsg{err: errOffline, tile: nil, upload: "", key: failed, gen: a.gen, image: 0})))

	_, ok = a.memo.get(failed)
	assert.False(t, ok, "a failed load keeps no tile")
	assert.True(t, a.waiting(failed))

	bigger := failed
	bigger.size = tileSize{cols: 40, rows: 20}
	assert.True(t, a.waiting(bigger), "the wait is the album's, at every size")

	clock = clock.Add(coverRetryWait)
	assert.False(t, a.waiting(failed), "the album is tried again once the wait is over")
	assert.Empty(t, a.waits)

	stale := memoKey(3)
	old := a.gen

	a.bump()

	assert.False(t, taken(a.land(&coverMsg{err: nil, tile: tile, upload: "", key: stale, gen: old, image: 0})))

	_, ok = a.memo.get(stale)
	assert.False(t, ok, "a stale tile is dropped")
}

// TestArtworkPlaying covers the current entry's tile: the tile of its album once drawn, and none
// without a current entry.
func TestArtworkPlaying(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, knownCovers())
	st := playingAlbum(local.Name, coverRef)
	key, ok := a.key(local.Name, coverRef, playerTile(), panelColor)
	require.True(t, ok)

	assert.Nil(t, a.playing(&st, playerTile(), panelColor), "nothing is drawn before the cover loads")

	a.memo.put(key, oneCell(panelColor))
	assert.Equal(t, oneCell(panelColor), a.playing(&st, playerTile(), panelColor))

	idle := playback.State{}
	assert.Nil(t, a.playing(&idle, playerTile(), panelColor))
}

// TestArtMsg covers the covers' messages reaching the model: the color depth, a landed tile, a
// failure that is logged, an album without a cover that is not, and other messages left to the
// rest of the model.
func TestArtMsg(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	m, _ := modelOver(t, &fakeBrowser{})
	m.log = zerolog.New(&logs).Level(zerolog.DebugLevel)
	m.view.artwork = newArtwork(t.Context(), knownCovers())

	assert.True(t, taken(m.artMsg(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})))
	assert.Equal(t, art.TrueColor, m.view.artwork.profile)

	gen := m.view.artwork.gen

	assert.True(t, taken(m.artMsg(coverMsg{err: sources.ErrNoArt, tile: nil, upload: "", key: memoKey(1), gen: gen, image: 0})))
	assert.Empty(t, logs.String(), "an album without a cover is not a failure")

	assert.True(t, taken(m.artMsg(coverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(2), gen: gen, image: 0})))
	assert.Contains(t, logs.String(), "could not load a cover")
	assert.Contains(t, logs.String(), errOffline.Error())

	logs.Reset()

	assert.True(t, taken(m.artMsg(coverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(3), gen: gen - 1, image: 0})))
	assert.Empty(t, logs.String(), "a stale failure is dropped unlogged")

	assert.False(t, taken(m.artMsg(tea.WindowSizeMsg{Width: 80, Height: 24})))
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

// TestArtworkKittyLoad covers loading a kitty graphics tile: its key carries the terminal's cell
// size, or a default one before the terminal gives it, the load takes an image ID and uploads
// it when it lands, a stale or failed load gives its ID back, and a screen of 256 colors with
// every 8-bit ID in use loads nothing.
func TestArtworkKittyLoad(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, knownCovers())
	a.gfx.protocol = graphics.Kitty
	src := sourcemocks.NewMockArtFetcher(t)

	key, ok := a.key(local.Name, coverRef, playerTile(), panelColor)
	require.True(t, ok)
	assert.Equal(t, defaultCell, key.cell)

	a.gfx.answers.CellSize(9, 19)
	key, _ = a.key(local.Name, coverRef, playerTile(), panelColor)
	assert.Equal(t, graphics.Size{Width: 9, Height: 19}, key.cell)

	msg, isCover := a.load(key, src)().(coverMsg)
	require.True(t, isCover)
	require.NoError(t, msg.err)
	require.NotZero(t, msg.image)
	assert.Contains(t, a.images.live, msg.image)

	upload, kept := a.land(&msg)
	require.True(t, kept)

	raw, isRaw := upload().(tea.RawMsg)
	require.True(t, isRaw)
	assert.Equal(t, msg.upload, raw.Msg)

	staleKey := key
	staleKey.size = cardTile()

	stale, _ := a.load(staleKey, src)().(coverMsg)
	require.NotZero(t, stale.image)
	a.bump()

	_, kept = a.land(&stale)
	assert.False(t, kept)
	assert.NotContains(t, a.images.live, stale.image, "a stale load gives its ID back")

	narrow := truecolorArt(t, knownCovers())
	narrow.depth(colorprofile.ANSI256)
	narrow.gfx.protocol = graphics.Kitty

	for id := graphics.ID(narrowFirst); id <= narrowLast; id++ {
		narrow.images.live[id] = true
	}

	key, _ = narrow.key(local.Name, coverRef, playerTile(), panelColor)
	assert.Nil(t, narrow.load(key, src), "no 8-bit ID is free")
	assert.NotContains(t, narrow.pending, key)
}
