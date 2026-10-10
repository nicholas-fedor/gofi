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

	return a
}

// TestArtworkKey covers which tiles draw a cover: an album with a ref over a panel of a fixed
// color, once the terminal's color depth is known, and never without covers, a loader, a known
// depth, an album ref, or over the terminal's own background or one of its 16 colors.
func TestArtworkKey(t *testing.T) {
	t.Parallel()

	drawing := truecolorArt(t, knownCovers())
	unknown := newArtwork(t.Context(), knownCovers())
	unloaded := truecolorArt(t, nil)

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
	assert.Equal(t, artTile(art.Render(quadrants(), nowViewArtWidth, nowViewArtHeight, art.TrueColor, panelColor)),
		msg.tile)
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

	assert.True(t, a.land(&coverMsg{err: nil, tile: tile, key: drawn, gen: a.gen}))
	assert.NotContains(t, a.pending, drawn)

	kept, ok := a.memo.get(drawn)
	require.True(t, ok)
	assert.Equal(t, tile, kept)

	bare := memoKey(2)

	assert.True(t, a.land(&coverMsg{err: sources.ErrNoArt, tile: nil, key: bare, gen: a.gen}))

	_, ok = a.memo.get(bare)
	assert.True(t, ok, "an album without a cover is not asked again")
	assert.False(t, a.waiting(bare))

	clock := time.Unix(1_000, 0)
	a.now = func() time.Time { return clock }
	failed := memoKey(4)

	assert.True(t, a.land(&coverMsg{err: errOffline, tile: nil, key: failed, gen: a.gen}))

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

	assert.False(t, a.land(&coverMsg{err: nil, tile: tile, key: stale, gen: old}))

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

	assert.True(t, m.artMsg(tea.ColorProfileMsg{Profile: colorprofile.TrueColor}))
	assert.Equal(t, art.TrueColor, m.view.artwork.profile)

	gen := m.view.artwork.gen

	assert.True(t, m.artMsg(coverMsg{err: sources.ErrNoArt, tile: nil, key: memoKey(1), gen: gen}))
	assert.Empty(t, logs.String(), "an album without a cover is not a failure")

	assert.True(t, m.artMsg(coverMsg{err: errOffline, tile: nil, key: memoKey(2), gen: gen}))
	assert.Contains(t, logs.String(), "could not load a cover")
	assert.Contains(t, logs.String(), errOffline.Error())

	logs.Reset()

	assert.True(t, m.artMsg(coverMsg{err: errOffline, tile: nil, key: memoKey(3), gen: gen - 1}))
	assert.Empty(t, logs.String(), "a stale failure is dropped unlogged")

	assert.False(t, m.artMsg(tea.WindowSizeMsg{Width: 80, Height: 24}))
}
