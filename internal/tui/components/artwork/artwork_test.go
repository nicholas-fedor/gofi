// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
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

// fakeCovers is a cover loader that serves covers from memory and records what it is asked,
// along with the source each load was given and the error of its context.
type fakeCovers struct {
	// err fails every load when set.
	err error
	// covers holds the covers by album ref. An album without one has no cover.
	covers map[string]image.Image
	// loads records each load as its source key, a slash and its album ref, in order.
	loads []string
	// srcs records the fetcher each load was given, in order.
	srcs []source.ArtFetcher
	// ctxErrs records the error of each load's context when it ran, in order.
	ctxErrs []error
}

// Album refs the cover tests play and list.
const (
	// coverRef is the ref of the album whose cover the tests know.
	coverRef = "Massive Attack\x1fMezzanine"
	// bareRef is the ref of an album without a cover.
	bareRef = "Massive Attack\x1fBlue Lines"
)

// fakeCovers serves the cover tests.
var _ CoverLoader = (*fakeCovers)(nil)

// Load records the call and returns the album's cover.
//
// Parameters:
//   - ctx: the context, whose error is recorded and returned.
//   - src: the album's source, which is recorded.
//   - key: the source's key, which is recorded.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - [image.Image]: the cover.
//   - error: the context's error, err, or [source.ErrNoArt] for an album without a cover.
func (f *fakeCovers) Load(ctx context.Context, src source.ArtFetcher, key, album string) (image.Image, error) {
	f.loads = append(f.loads, key+"/"+album)
	f.srcs = append(f.srcs, src)
	f.ctxErrs = append(f.ctxErrs, ctx.Err())

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if f.err != nil {
		return nil, f.err
	}

	img, ok := f.covers[album]
	if !ok {
		return nil, source.ErrNoArt
	}

	return img, nil
}

// knownCovers returns a loader that knows the cover of Massive Attack's Mezzanine.
//
// Returns:
//   - *fakeCovers: the loader.
func knownCovers() *fakeCovers {
	return &fakeCovers{covers: map[string]image.Image{coverRef: quadrants()}}
}

// quadrants returns a 32-pixel cover in four colors, one to a quarter. A tile of it differs cell
// by cell and shows where it was cropped and scaled.
//
// Returns:
//   - *image.RGBA: the cover.
func quadrants() *image.RGBA {
	const side = 32

	colors := [2][2]color.RGBA{
		{{R: 0xE0, G: 0x11, B: 0x5F, A: 0xFF}, {R: 0x11, G: 0xE0, B: 0x5F, A: 0xFF}},
		{{R: 0x11, G: 0x5F, B: 0xE0, A: 0xFF}, {R: 0xE0, G: 0xC0, B: 0x11, A: 0xFF}},
	}

	img := image.NewRGBA(image.Rect(0, 0, side, side))

	for y := range side {
		for x := range side {
			img.SetRGBA(x, y, colors[y*2/side][x*2/side])
		}
	}

	return img
}

// playingAlbum returns a playback state with one track of an album of a source current.
//
// Parameters:
//   - key: the key of the track's source.
//   - album: the ref of the track's album, or "".
//
// Returns:
//   - playback.State: the state.
func playingAlbum(key, album string) playback.State {
	return playback.State{
		Queue: []queue.Entry{{ID: 1, Item: queue.Item{
			Source: key, Ref: "/music/Massive Attack/Mezzanine/01 Angel.flac", Title: "Angel",
			Artist: "Massive Attack", Album: "Mezzanine", AlbumRef: album, Year: 1998, Duration: 6*time.Minute + 19*time.Second,
		}}},
		Current: 1, Position: time.Second, Duration: 6*time.Minute + 19*time.Second, Volume: 1, Status: playback.StatusPlaying,
	}
}

// textAt returns the text of one cell of a frame whose rows hold no wide characters.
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

	line, at := lines[row], 0

	for line != "" {
		cluster, width := ansi.FirstGraphemeCluster(line, ansi.GraphemeWidth)
		line = line[len(cluster):]

		if at == col {
			return cluster
		}

		at += max(width, 1)
	}

	require.Fail(t, "no cell", "column %d of row %d", col, row)

	return ""
}

// cellTile returns a tile of half-block cells.
//
// Parameters:
//   - cells: the cells row by row.
//
// Returns:
//   - *Tile: the tile.
func cellTile(cells [][]Cell) *Tile {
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

	drawing := truecolorArt(t, knownCovers())
	unknown := newArt(t, knownCovers())
	unloaded := truecolorArt(t, nil)
	unprobed := truecolorArt(t, knownCovers())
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

			key, ok := tt.covers.key(source.LocalKey, tt.album, cardSize, tt.bg)
			assert.Equal(t, tt.ok, ok)
			assert.Nil(t, tt.covers.Cover(source.LocalKey, tt.album, cardSize, tt.bg), "nothing is drawn yet")

			if tt.ok {
				assert.Equal(t, tileKey{
					source: source.LocalKey, album: coverRef, size: cardSize, profile: TrueColor, bg: panelColor,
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
		want Profile
	}{
		{name: "truecolor", profile: colorprofile.TrueColor, want: TrueColor},
		{name: "256 colors", profile: colorprofile.ANSI256, want: ANSI256},
		{name: "16 colors", profile: colorprofile.ANSI, want: 0},
		{name: "no colors", profile: colorprofile.ASCII, want: 0},
		{name: "not a terminal", profile: colorprofile.NoTTY, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newArt(t, knownCovers())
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

// TestArtworkReattach covers the covers moving to another terminal. The loads in flight stop and
// the probe starts again under the same mode. The depth, the waits and the images go.
func TestArtworkReattach(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, knownCovers())
	first, gen := a.ctx, a.gen
	a.pending[memoKey(1)] = true
	a.gfx.settled, a.gfx.mode = true, graphics.ParseMode("sixel")
	a.waits[coverAlbum{source: "local", album: "a"}] = time.Now()

	a.Reattach()

	require.ErrorIs(t, first.Err(), context.Canceled, "the loads in flight stop")
	assert.Equal(t, gen+1, a.gen)
	assert.Empty(t, a.pending)
	assert.Empty(t, a.waits)
	assert.False(t, a.gfx.settled, "the probe starts again")
	assert.Equal(t, graphics.ParseMode("sixel"), a.gfx.mode)
	assert.Equal(t, Profile(0), a.profile)
	assert.Empty(t, a.Farewell(), "no image is left to delete")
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

// TestArtworkPlaying covers the current entry's tile: the tile of its album once drawn, and none
// without a current entry.
func TestArtworkPlaying(t *testing.T) {
	t.Parallel()

	a := truecolorArt(t, knownCovers())
	st := playingAlbum(source.LocalKey, coverRef)
	key, ok := a.key(source.LocalKey, coverRef, playerSize, panelColor)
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
	a := New(t.Context(), knownCovers(), "auto", &logger)

	assert.True(t, taken(a.Take(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})))
	assert.Equal(t, TrueColor, a.profile)

	gen := a.gen

	assert.True(t, taken(a.Take(CoverMsg{err: source.ErrNoArt, tile: nil, upload: "", key: memoKey(1), gen: gen, image: 0})))
	assert.Empty(t, logs.String(), "an album without a cover is not a failure")

	assert.True(t, taken(a.Take(CoverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(2), gen: gen, image: 0})))
	assert.Contains(t, logs.String(), "could not load a cover")
	assert.Contains(t, logs.String(), errOffline.Error())

	logs.Reset()

	assert.True(t, taken(a.Take(CoverMsg{err: errOffline, tile: nil, upload: "", key: memoKey(3), gen: gen - 1, image: 0})))
	assert.Empty(t, logs.String(), "a stale failure is dropped unlogged")

	assert.False(t, taken(a.Take(tea.WindowSizeMsg{Width: 80, Height: 24})))
}

// TestLoads covers which artwork loads covers: one with a loader, and neither one without nor a
// nil artwork.
func TestLoads(t *testing.T) {
	t.Parallel()

	var none *Artwork

	assert.True(t, newArt(t, knownCovers()).Loads())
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
