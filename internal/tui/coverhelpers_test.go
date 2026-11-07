// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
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

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
)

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
var _ artwork.CoverLoader = (*fakeCovers)(nil)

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

// quadrants returns a 32-pixel cover in four colors, one to a quarter, so a tile of it differs
// cell by cell and shows where it was cropped and scaled.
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

// coverSource returns the local source that lists albums and fetches their covers through a mock
// fetcher, which a fake loader never calls.
//
// Parameters:
//   - t: the test.
//   - albums: the albums the source lists, most recently added first.
//
// Returns:
//   - source.Connection: the source.
func coverSource(t *testing.T, albums []catalog.Album) source.Connection {
	t.Helper()

	browser := &fakeBrowser{listing: albums, total: len(albums)}

	return source.Connection{
		Browser: browser, Searcher: nil, Art: sourcemocks.NewMockArtFetcher(t), Err: nil, Key: source.LocalKey,
		Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
	}
}

// coverAlbums returns local albums: Mezzanine, whose cover the tests know, then Blue Lines, which
// has none, then n fillers. A grid of them holds a cover, an album without one and fillers.
//
// Parameters:
//   - n: how many filler albums follow the first two.
//
// Returns:
//   - []catalog.Album: the albums.
func coverAlbums(n int) []catalog.Album {
	albums := make([]catalog.Album, 0, 2+n)
	albums = append(albums,
		catalog.Album{Source: source.LocalKey, Ref: coverRef, Title: "Mezzanine", Artist: "Massive Attack", Year: 1998},
		catalog.Album{Source: source.LocalKey, Ref: bareRef, Title: "Blue Lines", Artist: "Massive Attack", Year: 1991},
	)

	for i := range n {
		albums = append(albums, catalog.Album{
			Source: source.LocalKey, Ref: "Filler\x1f" + strings.Repeat("x", i+1), Title: "Filler", Artist: "Filler",
		})
	}

	return albums
}

// artModel builds a model over one source at a window size, with every page the first frame asks
// for landed. It loads covers through loader and paints in the named theme. It knows no color depth
// until the test sends one.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - loader: loads the covers, or nil.
//   - themeName: the ui.theme setting, such as gofi or terminal.
//   - src: the source.
//
// Returns:
//   - *Model: the model.
func artModel(t *testing.T, width, height int, loader artwork.CoverLoader, themeName string, src source.Connection) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{src}, Themes: themes, Theme: themeName, Appearance: "dark", Log: zerolog.Nop(),
		Covers: loader, CoverArt: "blocks",
	})

	_, cmd := m.Update(tea.EnvMsg{})
	drain(t, m, cmd)

	_, cmd = m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	drain(t, m, cmd)

	return m
}

// landing hands a message to the model and runs every command it starts, so the covers it asks
// for land.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - msg: the message.
func landing(t *testing.T, m *Model, msg tea.Msg) {
	t.Helper()

	_, cmd := m.Update(msg)
	drain(t, m, cmd)
}

// truecolor sends the model a truecolor terminal's color profile and lands the covers it asks
// for.
//
// Parameters:
//   - t: the test.
//   - m: the model.
func truecolor(t *testing.T, m *Model) {
	t.Helper()

	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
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
			Artist: "Massive Attack", Album: "Mezzanine", AlbumRef: album, Year: 1998, Duration: designtest.MinSec(6, 19),
		}}},
		Current: 1, Position: time.Second, Duration: designtest.MinSec(6, 19), Volume: 1, Status: playback.StatusPlaying,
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

// assertTile checks that a frame shows a tile with its top left cell at col and row: each cell
// the upper half block, in the tile's colors.
//
// Parameters:
//   - t: the test.
//   - cv: the frame.
//   - col: the tile's first column.
//   - row: the tile's first row.
//   - want: the tile's cells.
func assertTile(t *testing.T, cv *canvas.Canvas, col, row int, want [][]artwork.Cell) {
	t.Helper()

	require.NotEmpty(t, want)

	for y, cells := range want {
		for x, cell := range cells {
			paint := cv.StyleAt(col+x, row+y)

			assert.Equal(t, cell.Top, paint.FG, "the upper pixel of cell %d,%d", col+x, row+y)
			assert.Equal(t, cell.Bottom, paint.BG, "the lower pixel of cell %d,%d", col+x, row+y)
			assert.Equal(t, artwork.HalfBlock, textAt(t, cv, col+x, row+y))
		}
	}
}

// assertPlaceholder checks that a frame shows the art placeholder of the palette's theme in a
// tile with its top left cell at col and row.
//
// Parameters:
//   - t: the test.
//   - cv: the frame.
//   - col: the tile's first column.
//   - row: the tile's first row.
//   - size: the tile's size.
//   - pal: the palette the frame was painted with.
func assertPlaceholder(t *testing.T, cv *canvas.Canvas, col, row int, size artwork.TileSize, pal *style.Palette) {
	t.Helper()

	for y := range size.Rows {
		for x := range size.Cols {
			assert.Equal(t, pal.Theme.Color(theme.ArtPlaceholder), cv.StyleAt(col+x, row+y).BG,
				"the placeholder at %d,%d", col+x, row+y)
			assert.NotEqual(t, artwork.HalfBlock, textAt(t, cv, col+x, row+y))
		}
	}
}
