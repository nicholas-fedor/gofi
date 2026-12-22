// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork_test

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// everyCover returns a loader that knows a cover of each album, each in colors of its own, so a
// tile of it shows which album it is.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - *coverstest.Loader: the loader.
func everyCover(albums []catalog.Album) *coverstest.Loader {
	covers := make(map[string]image.Image, len(albums))
	for i := range albums {
		covers[albums[i].Ref] = albumCover(i)
	}

	return &coverstest.Loader{Covers: covers}
}

// albumCover returns the 32-pixel cover of the nth album of a listing.
//
// Its left half is a color of the album's own and its right half is clear. A tile of it then
// shows which album it is and the panel it is drawn over.
//
// Parameters:
//   - n: the album's place in the listing.
//
// Returns:
//   - *image.RGBA: the cover.
func albumCover(n int) *image.RGBA {
	const side = 32

	ink := color.RGBA{R: uint8(0x20 + 7*n), G: uint8(0xF0 - 5*n), B: uint8(0x40 + 3*n), A: 0xFF}
	img := image.NewRGBA(image.Rect(0, 0, side, side))

	for y := range side {
		for x := range side / 2 {
			img.SetRGBA(x, y, ink)
		}
	}

	return img
}

// coverRig builds the TUI over one source, with covers loaded through loader.
//
// The TUI draws the covers in the mode and paints in the theme that the caller picks, over a dark
// appearance. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - loader: loads the covers, or nil.
//   - mode: the ui.cover_art setting, such as blocks, kitty, or sixel.
//   - themeName: the ui.theme setting, such as gofi or terminal.
//   - mouse: whether the TUI takes the mouse.
//   - src: the source.
//
// Returns:
//   - *rig.Rig: the rig, without a window size.
func coverRig(t *testing.T, loader artwork.CoverLoader, mode, themeName string, mouse bool, src source.Connection) *rig.Rig {
	t.Helper()

	return rig.New(t, &rig.Config{
		Settings: map[string]string{
			settings.CoverArtKey: mode, settings.ThemeKey: themeName, settings.MouseKey: strconv.FormatBool(mouse),
		},
		Options: func(opts *assembly.Options) { opts.Covers = loader },
		Sources: []source.Connection{src},
	})
}

// artModel builds the TUI over one source at a window size, with every page the first frame
// requests loaded.
//
// It loads covers through the loader and draws them in half blocks, in the caller's theme. It knows
// no color depth until the test sends one. It is called inside a synctest bubble.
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
//   - *rig.Rig: the rig.
func artModel(t *testing.T, width, height int, loader artwork.CoverLoader, themeName string, src source.Connection) *rig.Rig {
	t.Helper()

	r := coverRig(t, loader, "blocks", themeName, false, src)
	r.Send(tea.EnvMsg{})
	r.Size(width, height)

	return r
}

// truecolor sends the TUI a truecolor terminal's color profile and completes the cover loads it
// starts.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func truecolor(t *testing.T, r *rig.Rig) {
	t.Helper()

	r.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
}

// darkTheme returns the built-in theme a ui.theme value picks over a dark appearance.
//
// Parameters:
//   - t: the test.
//   - name: the ui.theme value, such as gofi or terminal.
//
// Returns:
//   - *theme.Theme: the theme.
func darkTheme(t *testing.T, name string) *theme.Theme {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	th, err := theme.Resolve(themes, name, theme.Dark)
	require.NoError(t, err)

	return th
}

// backgroundOf returns the background color set by an SGR escape sequence, as its parameters.
//
// Parameters:
//   - t: the test.
//   - sgr: the escape sequence, such as a cell's style.
//
// Returns:
//   - string: the background's parameters, such as 48;2;10;20;30, or "" when it sets none.
func backgroundOf(t *testing.T, sgr string) string {
	t.Helper()

	params, ok := strings.CutPrefix(sgr, "\x1b[")
	require.True(t, ok, "%q is an SGR sequence", sgr)

	params, ok = strings.CutSuffix(params, "m")
	require.True(t, ok, "%q is an SGR sequence", sgr)

	fields, background := strings.Split(params, ";"), ""

	for i := 0; i < len(fields); i++ {
		code, err := strconv.Atoi(fields[i])
		require.NoError(t, err, "the parameters of %q", sgr)

		span := 1

		if (code == 38 || code == 48) && i+1 < len(fields) {
			span = 3
			if fields[i+1] == "2" {
				span = 5
			}
		}

		span = min(span, len(fields)-i)

		if code == 48 || code == 49 || (code >= 40 && code <= 47) || (code >= 100 && code <= 107) {
			background = strings.Join(fields[i:i+span], ";")
		}

		i += span - 1
	}

	return background
}

// assertTile checks that a frame shows a tile with its top left cell at col and row.
//
// Each cell shows the upper half block in the tile's colors.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows with their styles.
//   - col: the tile's first column.
//   - row: the tile's first row.
//   - want: the tile's cells.
func assertTile(t *testing.T, rows []string, col, row int, want [][]render.Cell) {
	t.Helper()

	require.NotEmpty(t, want)

	for y, cells := range want {
		for x, cell := range cells {
			paint := canvas.Style{FG: cell.Top, BG: cell.Bottom, Bold: false, Italic: false, Underline: false}

			assert.Equal(t, designtest.SGR(paint), designtest.CellStyle(t, rows[row+y], col+x),
				"the pixels of cell %d,%d", col+x, row+y)
			assert.Equal(t, render.HalfBlock, designtest.CellText(t, rows[row+y], col+x))
		}
	}
}

// assertPlaceholder checks that a frame shows the art placeholder of a theme in a tile with its
// top left cell at col and row, and what is drawn on it.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows with their styles.
//   - col: the tile's first column.
//   - row: the tile's first row.
//   - size: the tile's size.
//   - th: the theme the frame was painted in.
//   - shows: the tile's text row by row, or nil for a blank tile.
func assertPlaceholder(
	t *testing.T, rows []string, col, row int, size artwork.TileSize, th *theme.Theme, shows []string,
) {
	t.Helper()

	placeholder := designtest.SGR(canvas.Style{FG: nil, BG: th.Color(theme.ArtPlaceholder)})

	for y := range size.Rows {
		var text strings.Builder

		for x := range size.Cols {
			assert.Equal(t, backgroundOf(t, placeholder), backgroundOf(t, designtest.CellStyle(t, rows[row+y], col+x)),
				"the placeholder at %d,%d", col+x, row+y)

			text.WriteString(designtest.CellText(t, rows[row+y], col+x))
		}

		want := strings.Repeat(" ", size.Cols)
		if shows != nil {
			want = shows[y]
		}

		assert.Equal(t, want, text.String(), "row %d of the tile", y)
	}
}
