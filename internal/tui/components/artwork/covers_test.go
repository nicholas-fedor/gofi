// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork_test

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/query"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/full"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// shownTile is a cover tile a frame shows.
type shownTile struct {
	// album is the ref of the album whose cover the tile shows.
	album string
	// bg is the token of the panel the tile is drawn over.
	bg theme.Token
	// size is the tile's size.
	size artwork.TileSize
	// col is the tile's first column.
	col int
	// row is the tile's first row.
	row int
}

// Where the art tiles of the 120x36 boards start.
const (
	// playerArtCol is the first column of the player's cover.
	playerArtCol = 2
	// playerArtRow is the first row of the player's cover at 120x36.
	playerArtRow = 31
	// panelArtCol is the first column of the first album card's cover and the album detail's.
	panelArtCol = 26
	// nowViewTileCol is the first column of the Now playing view's cover.
	nowViewTileCol = 27
	// nowViewTileCols is the width of the Now playing view's cover in cells, from its board.
	nowViewTileCols = 32
	// nowViewTileRows is the height of the Now playing view's cover in cells, from its board.
	nowViewTileRows = 16
	// panelArtRow is the first row of the covers in the main panel.
	panelArtRow = 3
	// nextCardCol is how far the second album card's cover starts right of the first's. The cards
	// touch at 120x36, which leaves the panel's last column to the scrollbar.
	nextCardCol = 18
	// detailArtInset is how far the album detail's cover starts inside its panel's border.
	detailArtInset = 1
	// compactTop is how many rows the header and the tab strip take above the compact main panel.
	compactTop = 2
)

// The columns and row of the 120x36 player's shuffle, repeat, and favorite icons, from the boards.
const (
	// shuffleIconCol is the shuffle icon's first column.
	shuffleIconCol = 48
	// repeatIconCol is the repeat icon's first column.
	repeatIconCol = 69
	// starIconCol is the favorite star's first column.
	starIconCol = 73
	// controlIconRow is the frame row of the controls.
	controlIconRow = 32
)

// The cell the kitty graphics and sixel terminals of the tests answer the probe with, in pixels.
const (
	// cellWidth is the cell's width.
	cellWidth = 10
	// cellHeight is the cell's height.
	cellHeight = 20
)

// errLoad is a cover that could not be loaded.
var errLoad = errors.New("server is down")

// What an art tile shows without a cover, from the boards.
var (
	// playerLoading is the player's tile while its cover loads.
	playerLoading = []string{"        ", "loading…", "        ", "        "}
	// playerNote is the player's note in half blocks.
	playerNote = []string{"   ▄    ", "   █▀▄  ", " ▄▄█ ▀  ", " ▀▀     "}
	// cardNote is the note of an album card in half blocks.
	cardNote = []string{
		"                ", "        ▄       ", "        ██▄     ", "        █ ▀█    ",
		"        █  ▀    ", "    ▄████       ", "     ▀▀▀        ", "                ",
	}
)

// sixelImage matches where a sixel paint moves the cursor and the raster size of the image it
// draws there.
var sixelImage = regexp.MustCompile(`\x1b\[\d+;\d+H\x1bP0;1q"1;1;\d+;\d+`)

// tilesOf reads the cover tiles a frame shows, the player's first and then the main panel's in
// reading order.
//
// Each tile is a rectangle of upper half blocks. The note's half blocks are no cover. Its album and panel are the album of the listing
// and the panel whose cover the tile shows.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - albums: the listing the covers were drawn from.
//
// Returns:
//   - []shownTile: the tiles.
func tilesOf(t *testing.T, r *rig.Rig, albums []catalog.Album) []shownTile {
	t.Helper()

	rows := r.Rows()

	var tiles []shownTile

	for row := range rows {
		for _, run := range halfBlockRuns(rows[row]) {
			grown := false

			for i := range tiles {
				tile := &tiles[i]
				if tile.col == run[0] && tile.size.Cols == run[1] && tile.row+tile.size.Rows == row {
					tile.size.Rows++
					grown = true
				}
			}

			if !grown {
				tiles = append(tiles, shownTile{album: "", bg: "", size: artwork.TileSize{Cols: run[1], Rows: 1}, col: run[0], row: row})
			}
		}
	}

	th := darkTheme(t, "gofi")
	note := designtest.SGR(canvas.Style{FG: th.Color(theme.TextDim), BG: th.Color(theme.ArtPlaceholder)})

	tiles = slices.DeleteFunc(tiles, func(tile shownTile) bool {
		return designtest.CellStyle(t, rows[tile.row], tile.col) == note
	})

	for i := range tiles {
		tiles[i].album, tiles[i].bg = tileAlbum(t, rows, &tiles[i], th, albums)
	}

	slices.SortStableFunc(tiles, func(a, b shownTile) int {
		if (a.bg == theme.Surface) != (b.bg == theme.Surface) {
			if a.bg == theme.Surface {
				return -1
			}

			return 1
		}

		return 0
	})

	return tiles
}

// halfBlockRuns returns the runs of upper half blocks on a row, each as its first column and its
// width in cells.
//
// Parameters:
//   - row: the row, with or without its styles.
//
// Returns:
//   - [][2]int: the runs from left to right.
func halfBlockRuns(row string) [][2]int {
	var runs [][2]int

	line, at, start := ansi.Strip(row), 0, -1

	for line != "" {
		cluster, width := ansi.FirstGraphemeCluster(line, ansi.GraphemeWidth)
		line = line[len(cluster):]

		switch {
		case cluster == render.HalfBlock && start < 0:
			start = at
		case cluster != render.HalfBlock && start >= 0:
			runs = append(runs, [2]int{start, at - start})
			start = -1
		default:
		}

		at += max(width, 1)
	}

	if start >= 0 {
		runs = append(runs, [2]int{start, at - start})
	}

	return runs
}

// tileAlbum names the album and the panel of a tile.
//
// They are the album of the listing whose cover, drawn at the tile's size over the panel, shows
// cell for cell as the tile does.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows with their styles.
//   - tile: the tile.
//   - th: the theme the frame was painted in.
//   - albums: the listing the covers were drawn from.
//
// Returns:
//   - string: the album's ref, or "" when no album's cover matches.
//   - theme.Token: the panel's token.
func tileAlbum(
	t *testing.T, rows []string, tile *shownTile, th *theme.Theme, albums []catalog.Album,
) (string, theme.Token) {
	t.Helper()

	for _, bg := range []theme.Token{theme.Surface, theme.Background} {
		back, ok := th.RGB(bg)
		require.True(t, ok)

		for i := range albums {
			cells := render.Render(albumCover(i), tile.size.Cols, tile.size.Rows, render.TrueColor, back)
			if tileShows(t, rows, tile, cells) {
				return albums[i].Ref, bg
			}
		}
	}

	return "", ""
}

// tileShows reports whether a tile of a frame shows the cells of a picture.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows with their styles.
//   - tile: the tile.
//   - cells: the picture's cells.
//
// Returns:
//   - bool: whether every cell of the tile shows the picture's cell.
func tileShows(t *testing.T, rows []string, tile *shownTile, cells [][]render.Cell) bool {
	t.Helper()

	for y, line := range cells {
		for x, cell := range line {
			paint := designtest.SGR(canvas.Style{FG: cell.Top, BG: cell.Bottom, Bold: false, Italic: false, Underline: false})
			if designtest.CellStyle(t, rows[tile.row+y], tile.col+x) != paint {
				return false
			}
		}
	}

	return true
}

// wantedOf describes the tiles a frame shows, read as rectangles of upper half blocks, by their
// albums and sizes.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - albums: the listing the covers were drawn from.
//
// Returns:
//   - []string: each tile as its album ref, a space, and its width in cells divided by 8.
func wantedOf(t *testing.T, r *rig.Rig, albums []catalog.Album) []string {
	t.Helper()

	tiles := tilesOf(t, r, albums)
	out := make([]string, 0, len(tiles))

	for _, tile := range tiles {
		assert.Equal(t, tile.size.Cols, 2*tile.size.Rows, "a tile is twice as wide as it is tall")

		out = append(out, tile.album+" "+string(rune('0'+tile.size.Cols/8)))
	}

	return out
}

// TestWantedArt covers the art tiles each frame shows.
//
// In the full layout, those are the player's cover and the cover in the main panel. The main panel
// shows the cover of the Now playing view, of the album detail, or of every loaded album card in
// the grid.
//
// The album list, the Search view, and the Settings view show none. While no track is current, the
// player shows no cover.
//
// The compact layout shows the main panel's covers alone, since its player has no cover, and its
// shorter Now playing view a smaller square one. The mini layouts show no cover.
//
// Each tile loads its cover once, in the order the frame shows them.
func TestWantedArt(t *testing.T) {
	t.Parallel()

	// tests lists each window size, keys, playback, and the tiles the frame shows.
	tests := []struct {
		// name names the case.
		name string
		// keys are the names of the keys pressed.
		keys []string
		// want describes the tiles, each as its album ref, a space, and its width in cells over 8.
		want []string
		// width is the window width.
		width int
		// height is the window height.
		height int
		// idle reports whether nothing plays.
		idle bool
	}{
		{name: "full layout", width: 120, height: 36, want: []string{coverstest.CoverRef + " 1"}},
		{name: "nothing playing", width: 120, height: 36, idle: true, want: []string{}},
		{name: "compact layout", width: 80, height: 24, want: []string{}},
		{name: "mini layout", width: 60, height: 12, want: []string{}},
		{
			name: "now playing view", width: 120, height: 36, keys: []string{"o"},
			want: []string{coverstest.CoverRef + " 1", coverstest.CoverRef + " 4"},
		},
		{name: "compact now playing view", width: 80, height: 24, keys: []string{"o"}, want: []string{coverstest.CoverRef + " 3"}},
		{name: "compact album detail", width: 80, height: 24, keys: []string{"enter"}, want: []string{coverstest.CoverRef + " 2"}},
		{
			name: "album detail", width: 120, height: 36, keys: []string{"enter"},
			want: []string{coverstest.CoverRef + " 1", coverstest.CoverRef + " 2"},
		},
		{
			name: "album grid", width: 120, height: 36, keys: []string{"v"},
			want: []string{coverstest.CoverRef + " 1", coverstest.CoverRef + " 2", coverstest.BareRef + " 2", "Filler\x1fx 2"},
		},
		{name: "search", width: 120, height: 36, keys: []string{"/"}, want: []string{coverstest.CoverRef + " 1"}},
		{name: "settings", width: 120, height: 36, keys: []string{","}, want: []string{coverstest.CoverRef + " 1"}},
		{
			name: "queue", width: 120, height: 36, keys: []string{panelview.TabQueue.Key()},
			want: []string{coverstest.CoverRef + " 1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				albums := coverstest.Albums(1)
				covers := everyCover(albums)
				r := artModel(t, tt.width, tt.height, covers, "gofi", coverstest.Source(t, albums))
				truecolor(t, r)

				if !tt.idle {
					r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
				}

				r.Press(tt.keys...)

				assert.Equal(t, tt.want, wantedOf(t, r, albums))

				var loads []string
				for _, want := range tt.want {
					loads = append(loads, source.LocalKey+"/"+want[:len(want)-2])
				}

				assert.Equal(t, loads, covers.Loads, "each tile loads its cover once")
			})
		})
	}
}

// TestWantedArtGridScroll covers the grid's covers following its scroll position.
//
// They are the covers of the cards of the rows in view, whose albums have loaded.
func TestWantedArtGridScroll(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		albums := coverstest.Albums(30)
		r := artModel(t, 120, 36, everyCover(albums), "gofi", coverstest.Source(t, albums))
		truecolor(t, r)
		r.Press("v")

		tiles := tilesOf(t, r, albums)
		cols, rows := map[int]bool{}, map[int]bool{}

		for _, tile := range tiles {
			cols[tile.col], rows[tile.row] = true, true
		}

		require.Positive(t, len(cols)*len(rows))
		assert.Len(t, tiles, len(cols)*len(rows), "a full grid shows a cover per card")
		assert.Contains(t, r.Frame(), fmt.Sprintf("1–%d of %d", len(cols)*len(rows), len(albums)),
			"the grid holds a card per cover")
		assert.Equal(t, coverstest.CoverRef, tiles[0].album)

		for range rows {
			r.Press("down")
		}

		tiles = tilesOf(t, r, albums)
		require.NotEmpty(t, tiles)
		assert.NotEqual(t, coverstest.CoverRef, tiles[0].album, "the first row scrolled away")
		assert.NotEmpty(t, tiles[0].album, "the first card shows its album's cover")
		assert.Equal(t, theme.Background, tiles[0].bg)
	})
}

// TestLoadArt covers loading the covers a frame shows.
//
// The cases are these:
//   - each from its album's source, once while it loads and not again once drawn.
//   - an album without a cover, not again either.
//   - a source the TUI does not list, one that has no covers, and never.
//   - a TUI without a loader, which requests nothing.
func TestLoadArt(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		covers := coverstest.Known()
		src := coverstest.Source(t, coverstest.Albums(0))
		r := artModel(t, 120, 36, covers, "gofi", src)
		truecolor(t, r)

		cmd := r.Update(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		require.NotNil(t, cmd)

		again := r.Update(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		assert.Nil(t, again, "a cover in flight is not asked for again")

		r.Run(cmd)
		assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads)
		assert.Same(t, src.Art, covers.Srcs[0], "the cover comes from the album's own source")

		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.BareRef)))
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.BareRef)))
		assert.Equal(t, []string{"local/" + coverstest.CoverRef, "local/" + coverstest.BareRef}, covers.Loads,
			"a drawn cover and an album without one are not loaded again")

		r.Send(live.StateMsg(coverstest.Playing("subsonic:3", coverstest.CoverRef)))
		assert.Len(t, covers.Loads, 2, "a source the TUI does not list has no covers")

		bare := coverstest.Source(t, coverstest.Albums(0))
		bare.Art = nil
		none := artModel(t, 120, 36, covers, "gofi", bare)
		truecolor(t, none)
		none.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		assert.Len(t, covers.Loads, 2, "a source without covers loads none")

		unloaded := artModel(t, 120, 36, nil, "gofi", src)
		truecolor(t, unloaded)
		assert.Nil(t, unloaded.Update(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef))))
	})
}

// TestArtTilesDrawn covers each art tile of the 120x36 boards drawing the known cover once it has
// loaded.
//
// [render.Render] draws it at the tile's size over the panel's surface. The tiles are these:
//   - the player's 8x4 cover in the Now playing panel.
//   - the 32x16 cover of the Now playing view.
//   - the 16x8 cover of the album detail.
//   - the 16x8 covers of the Albums grid's cards, where an album without a cover keeps the
//     placeholder.
func TestArtTilesDrawn(t *testing.T) {
	t.Parallel()

	// tests lists each tile, the keys that show it, and where it starts.
	tests := []struct {
		// name names the case.
		name string
		// keys are the names of the keys pressed before the cover loads.
		keys []string
		// bg is the token of the panel behind the tile.
		bg theme.Token
		// size is the tile's size.
		size artwork.TileSize
		// col is the tile's first column.
		col int
		// row is the tile's first row.
		row int
	}{
		{name: "player", keys: nil, bg: theme.Surface, size: full.PlayerTile(), col: playerArtCol, row: playerArtRow},
		{
			name: "now playing view", keys: []string{"o"}, bg: theme.Background,
			size: artwork.TileSize{Cols: nowViewTileCols, Rows: nowViewTileRows}, col: nowViewTileCol, row: panelArtRow,
		},
		{
			name: "album detail", keys: []string{"enter"}, bg: theme.Background,
			size: detail.Tile(), col: panelArtCol, row: panelArtRow,
		},
		{
			name: "album grid", keys: []string{"v"}, bg: theme.Background, size: grid.CardTile(),
			col: panelArtCol, row: panelArtRow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := artModel(t, 120, 36, coverstest.Known(), "gofi", coverstest.Source(t, coverstest.Albums(3)))
				truecolor(t, r)
				r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
				r.Press(tt.keys...)

				th := darkTheme(t, "gofi")

				bg, ok := th.RGB(tt.bg)
				require.True(t, ok)

				rows := r.Rows()
				assertTile(t, rows, tt.col, tt.row, render.Render(coverstest.Quadrants(), tt.size.Cols, tt.size.Rows, render.TrueColor, bg))

				if tt.name == "album grid" {
					assertPlaceholder(t, rows, tt.col+nextCardCol, tt.row, grid.CardTile(), th, cardNote)
				}
			})
		})
	}
}

// TestArtTilesPlaceholder covers what the player's art tile shows without a cover:
//   - "loading…" while the cover loads.
//   - the note for an album without a cover, for one whose cover fails to load, for a radio station
//     without art, and for a source that fetches no covers.
//   - nothing without a loader, under the Terminal theme, which uses the terminal's own colors, and
//     in a terminal of fewer than 256 colors.
//
// Only an album of a source with covers starts a load.
func TestArtTilesPlaceholder(t *testing.T) {
	t.Parallel()

	// tests lists each case, the theme and color depth it draws in, and what plays.
	tests := []struct {
		// name names the case.
		name string
		// theme is the ui.theme setting.
		theme string
		// source is the key of the playing track's source.
		source string
		// album is the ref of the playing track's album.
		album string
		// wantLoads are the loads the loader receives.
		wantLoads []string
		// shows is the tile's text row by row, or nil for a blank tile.
		shows []string
		// err fails every load when set.
		err error
		// profile is the terminal's color profile.
		profile colorprofile.Profile
		// loader reports whether the TUI has a loader.
		loader bool
		// land reports whether the loads land before the frame is drawn.
		land bool
	}{
		{
			name: "loading", theme: "gofi", source: source.LocalKey, album: coverstest.CoverRef, profile: colorprofile.TrueColor,
			loader: true, land: false, wantLoads: nil, shows: playerLoading,
		},
		{
			name: "no cover", theme: "gofi", source: source.LocalKey, album: coverstest.BareRef, profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: []string{"local/" + coverstest.BareRef}, shows: playerNote,
		},
		{
			name: "failed", theme: "gofi", source: source.LocalKey, album: coverstest.CoverRef, profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: []string{"local/" + coverstest.CoverRef}, shows: playerNote, err: errLoad,
		},
		{
			name: "source without covers", theme: "gofi", source: "subsonic:3", album: coverstest.CoverRef,
			profile: colorprofile.TrueColor, loader: true, land: true, wantLoads: nil, shows: playerNote,
		},
		{
			name: "radio", theme: "gofi", source: source.RadioKey, album: "", profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: nil, shows: playerNote,
		},
		{
			name: "no loader", theme: "gofi", source: source.LocalKey, album: coverstest.CoverRef, profile: colorprofile.TrueColor,
			loader: false, land: true, wantLoads: nil,
		},
		{
			name: "terminal theme", theme: theme.Terminal().ID, source: source.LocalKey, album: coverstest.CoverRef,
			profile: colorprofile.TrueColor, loader: true, land: true, wantLoads: nil,
		},
		{
			name: "16 colors", theme: "gofi", source: source.LocalKey, album: coverstest.CoverRef, profile: colorprofile.ANSI,
			loader: true, land: true, wantLoads: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				covers := coverstest.Known()
				covers.Err = tt.err

				var loader artwork.CoverLoader
				if tt.loader {
					loader = covers
				}

				r := artModel(t, 120, 36, loader, tt.theme, coverstest.Source(t, coverstest.Albums(0)))
				r.Send(tea.ColorProfileMsg{Profile: tt.profile})

				cmd := r.Update(live.StateMsg(coverstest.Playing(tt.source, tt.album)))
				if tt.land {
					r.Run(cmd)
				}

				assertPlaceholder(t, r.Rows(), playerArtCol, playerArtRow, full.PlayerTile(), darkTheme(t, tt.theme), tt.shows)
				assert.Equal(t, tt.wantLoads, covers.Loads)
			})
		})
	}
}

// TestArtTilesCompact covers the compact layout drawing the album detail's cover.
//
// An album detail whose cover drew at 120x36 shows the same cover once the window shrinks to 80x24,
// at the compact detail's place, and again once the window grows back. The cover loads once, since
// each size draws from the tile already drawn.
func TestArtTilesCompact(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		covers := coverstest.Known()
		r := artModel(t, 120, 36, covers, "gofi", coverstest.Source(t, coverstest.Albums(0)))
		truecolor(t, r)
		r.Press("enter")

		th := darkTheme(t, "gofi")

		background, ok := th.RGB(theme.Background)
		require.True(t, ok)

		cover := render.Render(coverstest.Quadrants(), grid.CardTile().Cols, grid.CardTile().Rows, render.TrueColor, background)
		assertTile(t, r.Rows(), panelArtCol, panelArtRow, cover)

		r.Size(80, 24)

		// The album detail is still open, with its panel titled with the album.
		r.Cell("╭─ Mezzanine")

		// The compact detail's cover starts inside the panel's border, below the header and tabs.
		assertTile(t, r.Rows(), detailArtInset+1, compactTop+1+detailArtInset, cover)

		r.Size(120, 36)
		assertTile(t, r.Rows(), panelArtCol, panelArtRow, cover)
		assert.Equal(t, []string{"local/" + coverstest.CoverRef}, covers.Loads, "the drawn cover is not loaded again")
	})
}

// TestArtTiles256 covers a terminal of 256 colors drawing the cover in the nearest colors of the
// xterm palette.
func TestArtTiles256(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := artModel(t, 120, 36, coverstest.Known(), "gofi", coverstest.Source(t, coverstest.Albums(0)))
		r.Send(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))

		surface, ok := darkTheme(t, "gofi").RGB(theme.Surface)
		require.True(t, ok)

		rows := r.Rows()
		size := full.PlayerTile()
		want := render.Render(coverstest.Quadrants(), size.Cols, size.Rows, render.ANSI256, surface)

		assertTile(t, rows, playerArtCol, playerArtRow, want)
		assert.True(t, strings.HasPrefix(backgroundOf(t, designtest.CellStyle(t, rows[playerArtRow], playerArtCol)), "48;5;"),
			"a color of the xterm palette")
	})
}

// startCovers starts a TUI of 120 by 36 cells in truecolor, for a terminal that answered the probe with
// a 10 by 20 pixel cell.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - r: the rig.
//   - env: the program's environment.
func startCovers(r *rig.Rig, env tea.EnvMsg) {
	r.Update(env)
	r.Update(uv.CellSizeEvent{Width: cellWidth, Height: cellHeight})
	r.Update(tea.ImageSupportMsg{})
	r.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	r.Size(120, 36)
}

// kittyModel returns the TUI drawing covers with kitty graphics in truecolor, for a terminal that
// answered the probe with a 10 by 20 pixel cell.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - themeName: the ui.theme setting, such as gofi or terminal.
//
// Returns:
//   - *rig.Rig: the rig, 120 by 36 cells.
func kittyModel(t *testing.T, themeName string) *rig.Rig {
	t.Helper()

	r := coverRig(t, coverstest.Known(), "kitty", themeName, false, coverstest.Source(t, coverstest.Albums(0)))
	startCovers(r, tea.EnvMsg{})

	return r
}

// TestKittyCovers covers a cover drawn with kitty graphics through the TUI.
//
// The cases are these:
//   - the load uploads the picture once.
//   - the player's tile draws its placeholders over the placeholder's background.
//   - a resize queries the cell size again.
//   - a cell size that changes draws the cover again at the new size.
//   - quitting deletes every image once.
//   - a TUI that drew no image with kitty graphics deletes none.
func TestKittyCovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := kittyModel(t, "gofi")

		upload := r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		require.Contains(t, upload, "a=T")

		rows := r.Rows()
		require.Equal(t, graphics.Placeholder(0, 0), designtest.CellText(t, rows[playerArtRow], playerArtCol), "the player shows the cover")
		assert.Equal(t, graphics.Placeholder(3, 7), designtest.CellText(t, rows[playerArtRow+3], playerArtCol+7))

		placeholder := designtest.SGR(canvas.Style{FG: nil, BG: darkTheme(t, "gofi").Color(theme.ArtPlaceholder)})
		assert.Equal(t, backgroundOf(t, placeholder), backgroundOf(t, designtest.CellStyle(t, rows[playerArtRow], playerArtCol)))

		assert.Empty(t, r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef))),
			"an uploaded cover is not sent again")

		assert.Contains(t, r.Send(uv.CellSizeEvent{Width: 12, Height: 24}), "a=T", "the new size is drawn")

		assert.Contains(t, r.Screen().Farewell(), "a=d")
		assert.Empty(t, r.Screen().Farewell(), "every image is deleted once")

		blocks := artModel(t, 120, 36, coverstest.Known(), "gofi", coverstest.Source(t, coverstest.Albums(0)))
		truecolor(t, blocks)
		blocks.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
		assert.Empty(t, blocks.Screen().Farewell(), "no covers")
	})
}

// TestReattachForgetsCovers covers a reattach forgetting the kitty graphics images the terminal
// before was sent. The TUI then deletes none on the new terminal and sends the cover to it again.
func TestReattachForgetsCovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := kittyModel(t, "gofi")

		playing := live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef))
		require.Contains(t, r.Send(playing), "a=T")

		r.Screen().Reattach()
		assert.Empty(t, r.Screen().Farewell(), "the new terminal holds no image to delete")
	})
}

// TestControlIconPictures covers the player drawing the placeholders of the shuffle and repeat
// pictures in place of their glyphs, on a kitty graphics screen.
func TestControlIconPictures(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := kittyModel(t, "gofi")
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, "")))

		rows := r.Rows()
		for _, col := range []int{shuffleIconCol, repeatIconCol} {
			assert.Equal(t, graphics.Placeholder(0, 0), designtest.CellText(t, rows[controlIconRow], col), "column %d", col)
			assert.Equal(t, graphics.Placeholder(0, 1), designtest.CellText(t, rows[controlIconRow], col+1), "column %d", col+1)
		}
	})
}

// TestControlIconsWithoutPictures covers screens the icons keep their glyphs on.
//
// One is drawn in half blocks. The other is in the Terminal theme, whose colors the terminal sets.
func TestControlIconsWithoutPictures(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		blocks := artModel(t, 120, 36, nil, "gofi", coverstest.Source(t, coverstest.Albums(0)))
		truecolor(t, blocks)
		blocks.Send(live.StateMsg(coverstest.Playing(source.LocalKey, "")))
		assert.Equal(t, style.GlyphShuffle, designtest.CellText(t, blocks.Rows()[controlIconRow], shuffleIconCol))

		terminal := kittyModel(t, "terminal")
		terminal.Send(live.StateMsg(coverstest.Playing(source.LocalKey, "")))
		assert.Equal(t, style.GlyphShuffle, designtest.CellText(t, terminal.Rows()[controlIconRow], shuffleIconCol))
	})
}

// TestCoverArtSetting covers ui.cover_art changing while gofi runs reaching the covers.
//
// Under the blocks mode the covers draw as blocks without a probe of the terminal. A forced mode
// probes the terminal and takes over once the answers arrive.
func TestCoverArtSetting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := coverRig(t, coverstest.Known(), "auto", "gofi", false, coverstest.Source(t, coverstest.Albums(0)))
		r.Size(120, 36)
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))

		assert.Nil(t, r.Update(artwork.ModeMsg{Mode: "blocks"}), "no environment yet")
		assert.Nil(t, r.Update(tea.EnvMsg{"TERM=xterm-ghostty"}))

		// The cover draws in half blocks once the color depth is known.
		truecolor(t, r)

		surface, ok := darkTheme(t, "gofi").RGB(theme.Surface)
		require.True(t, ok)

		size := full.PlayerTile()
		assertTile(t, r.Rows(), playerArtCol, playerArtRow,
			render.Render(coverstest.Quadrants(), size.Cols, size.Rows, render.TrueColor, surface))

		r.Update(artwork.ModeMsg{Mode: "sixel"})
		r.Send(tea.ImageSupportMsg{})
		assert.Equal(t, "⠀", designtest.CellText(t, r.Rows()[playerArtRow], playerArtCol), "the blank a sixel image is drawn over")
	})
}

// TestCoverArtOption covers the TUI starting in the mode its settings give.
func TestCoverArtOption(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := coverRig(t, coverstest.Known(), "blocks", "gofi", false, coverstest.Source(t, coverstest.Albums(0)))
		r.Size(120, 36)
		r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))

		assert.Nil(t, r.Update(tea.EnvMsg{"TERM=xterm-kitty"}), "blocks asks the terminal nothing")

		// The cover draws in half blocks once the color depth is known.
		truecolor(t, r)

		surface, ok := darkTheme(t, "gofi").RGB(theme.Surface)
		require.True(t, ok)

		size := full.PlayerTile()
		assertTile(t, r.Rows(), playerArtCol, playerArtRow,
			render.Render(coverstest.Quadrants(), size.Cols, size.Rows, render.TrueColor, surface))
	})
}

// TestAskCellSize covers asking the cell size again.
//
// It is asked only after a resize, and not while covers draw in half blocks. Bubble Tea asks by itself
// once the cover probe ended, which zellij never gets.
func TestAskCellSize(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		resize := tea.WindowSizeMsg{Width: 120, Height: 36}
		assert.NotContains(t, kittyModel(t, "gofi").Send(resize), query.CellSize, "the cover probe ended")

		r := coverRig(t, coverstest.Known(), "kitty", "gofi", false, coverstest.Source(t, coverstest.Albums(0)))
		startCovers(r, tea.EnvMsg{"ZELLIJ=0"})

		assert.NotContains(t, r.Send(tea.KeyPressMsg{}), query.CellSize)
		assert.Equal(t, query.CellSize, r.Send(resize))

		blocks := artModel(t, 120, 36, coverstest.Known(), "gofi", coverstest.Source(t, coverstest.Albums(0)))
		truecolor(t, blocks)
		assert.NotContains(t, blocks.Send(resize), query.CellSize, "no kitty graphics")
	})
}

// sixelModel returns the TUI drawing covers as sixel in truecolor, for a terminal that answered the
// probe with a 10 by 20 pixel cell.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - mouse: whether the TUI takes the mouse.
//
// Returns:
//   - *rig.Rig: the rig, 120 by 36 cells.
func sixelModel(t *testing.T, mouse bool) *rig.Rig {
	t.Helper()

	r := coverRig(t, coverstest.Known(), "sixel", "gofi", mouse, coverstest.Source(t, coverstest.Albums(0)))
	startCovers(r, tea.EnvMsg{})

	return r
}

// sixelAt returns how a sixel paint starts an image of a tile.
//
// It moves the cursor to the tile's first cell and gives the image's size in pixels. That size is
// the tile's cells of 10 by 20 pixels, cut to a whole number of sixel bands.
//
// Parameters:
//   - col: the tile's first column.
//   - row: the tile's first row.
//   - size: the tile's size.
//
// Returns:
//   - string: the start of the image.
func sixelAt(col, row int, size artwork.TileSize) string {
	width, height := size.Cols*cellWidth, size.Rows*cellHeight

	return ansi.CursorPosition(col+1, row+1) + fmt.Sprintf("\x1bP0;1q\"1;1;%d;%d", width, height-height%graphics.SixelBand)
}

// lastPaint returns the images the last sixel paint among what was written draws, each as the
// cursor move and the raster size that start it.
//
// Parameters:
//   - written: what was written to the terminal.
//
// Returns:
//   - []string: the starts of the images, in the order the paint draws them.
func lastPaint(written string) []string {
	at := strings.LastIndex(written, ansi.SaveCursor)
	if at < 0 {
		return nil
	}

	return sixelImage.FindAllString(written[at:], -1)
}

// TestSixelCovers covers a cover drawn as sixel through the TUI.
//
// The cases are these:
//   - the player's tile reserves its cells and places the image, beside the player's shuffle,
//     repeat, and favorite icons.
//   - a paint draws it at the tile's cell after the frame.
//   - the same frame again paints nothing.
//   - a resize paints again, since the screen is redrawn whole.
func TestSixelCovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := sixelModel(t, false)

		paint := r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))

		assert.Equal(t, "⠀", designtest.CellText(t, r.Rows()[playerArtRow], playerArtCol), "the blank a sixel image is drawn over")

		icon := artwork.TileSize{Cols: artwork.ControlIconWidth, Rows: 1}
		shown := lastPaint(paint)
		require.Len(t, shown, 4, "the cover, then the shuffle, repeat and favorite icons")
		assert.Equal(t, sixelAt(playerArtCol, playerArtRow, full.PlayerTile()), shown[0])

		for i, col := range []int{shuffleIconCol, repeatIconCol, starIconCol} {
			assert.Equal(t, sixelAt(col, controlIconRow, icon), shown[1+i])
		}

		at := ansi.SaveCursor + sixelAt(playerArtCol, playerArtRow, full.PlayerTile())
		assert.True(t, strings.HasPrefix(paint, at), "8x4 cells of 10x20, %.40q", paint)
		assert.True(t, strings.HasSuffix(paint, ansi.RestoreCursor))

		assert.Empty(t, r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef))),
			"the same frame plans nothing")

		resized := r.Send(tea.WindowSizeMsg{Width: 120, Height: 36})
		assert.Contains(t, resized, at, "a resize plans a paint")
	})
}

// TestITerm2Cover covers a cover drawn in iTerm2, which auto draws as an inline image even when the
// terminal tells no cell size. A paint draws it at the player tile's first cell, over all its cells.
func TestITerm2Cover(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := coverRig(t, coverstest.Known(), "auto", "gofi", false, coverstest.Source(t, coverstest.Albums(0)))

		r.Update(tea.EnvMsg{})
		r.Update(tea.TerminalVersionMsg{Name: "iTerm2 3.7.10"})
		r.Update(tea.ImageSupportMsg{})
		r.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		r.Size(120, 36)

		paint := r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))

		at := ansi.SaveCursor + ansi.CursorPosition(playerArtCol+1, playerArtRow+1) + "\x1b]1337;File="
		require.True(t, strings.HasPrefix(paint, at), "%.60q", paint)

		options, _, _ := strings.Cut(strings.TrimPrefix(paint, at), ":")
		assert.Contains(t, options, fmt.Sprintf("width=%d;height=%d;", full.PlayerTile().Cols, full.PlayerTile().Rows))
		assert.NotContains(t, paint, "\x1bP", "no sixel")
		assert.Equal(t, 4, strings.Count(paint, "1337;File="), "the cover, then the shuffle, repeat, and favorite icons")
	})
}

// TestSixelAfterBlocks covers cover art that draws as blocks for a while and then as sixel again.
//
// No paint draws a sixel image over the frames drawn as blocks, even after a resize, and the view
// shows those frames rather than one kept from the sixel frames. The paint draws the images once
// more as sixel returns, since those frames wiped them.
func TestSixelAfterBlocks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := sixelModel(t, false)

		at := sixelAt(playerArtCol, playerArtRow, full.PlayerTile())
		require.Contains(t, r.Send(live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef))), at)

		assert.NotContains(t, r.Send(artwork.ModeMsg{Mode: "blocks"}), at, "blocks paint no image")
		assert.NotContains(t, r.Send(tea.WindowSizeMsg{Width: 120, Height: 36}), at, "nor does a resize")

		later := coverstest.Playing(source.LocalKey, coverstest.CoverRef)
		later.Position += time.Minute

		r.Send(live.StateMsg(later))

		// The view comes first, since a redraw writes to the canvas a kept frame would share.
		shown := r.Screen().View().Content
		assert.Equal(t, r.Screen().Frame().Render(), shown, "the view shows the frame of now, not one the sixel frames kept")
		assert.Contains(t, r.Send(artwork.ModeMsg{Mode: "sixel"}), at, "sixel paints the image again")
	})
}

// TestSixelCovered covers the help overlay over the Albums grid.
//
// The frame leaves out the covers the overlay lies over, so no paint draws them over it, and they
// come back once it closes.
func TestSixelCovered(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := sixelModel(t, true)

		r.Press("2")

		shown := len(lastPaint(r.Send(r.Key("v"))))
		require.NotZero(t, shown, "the grid's covers")

		// The mouse's zones are kept too, so a click on the shuffle icon calls the controller.
		r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.Click(shuffleIconCol, controlIconRow)

		icon := artwork.TileSize{Cols: artwork.ControlIconWidth, Rows: 1}
		open := lastPaint(r.Send(r.Key("?")))
		assert.Equal(t, []string{
			sixelAt(playerArtCol, playerArtRow, full.PlayerTile()), sixelAt(shuffleIconCol, controlIconRow, icon), sixelAt(repeatIconCol, controlIconRow, icon),
			sixelAt(starIconCol, controlIconRow, icon),
		}, open, "the paint leaves out the covers under the overlay and keeps the player's note and icons")
		assert.Less(t, len(open), shown)

		assert.Len(t, lastPaint(r.Send(r.Key("?"))), shown)
	})
}
