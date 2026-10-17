// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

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
	// panelArtRow is the first row of the covers in the main panel.
	panelArtRow = 3
	// nextCardCol is how far the second album card's cover starts right of the first's.
	nextCardCol = 19
)

// TestDrawArtTile covers drawing a tile: each cell the upper half block with its upper pixel's
// color in front and its lower pixel's behind, the tile cut to an area smaller than it, and a
// nil tile leaving the cells as they were.
func TestDrawArtTile(t *testing.T) {
	t.Parallel()

	red, blue := color.RGBA{R: 0xFF, A: 0xFF}, color.RGBA{B: 0xFF, A: 0xFF}
	tile := cellTile([][]art.Cell{
		{{Top: red, Bottom: blue}, {Top: blue, Bottom: red}},
		{{Top: red, Bottom: red}, {Top: blue, Bottom: blue}},
	})
	under := canvas.Style{FG: nil, BG: ansi.BrightBlack}

	cv := canvas.New(4, 3, under)
	drawArtTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 1, Height: 2}, tile)

	assert.Equal(t, canvas.Style{FG: red, BG: blue}, cv.StyleAt(1, 1))
	assert.Equal(t, canvas.Style{FG: red, BG: red}, cv.StyleAt(1, 2))
	assert.Equal(t, art.HalfBlock, textAt(t, cv, 1, 1))
	assert.Equal(t, under, cv.StyleAt(2, 1), "the tile is cut to its area")
	assert.Equal(t, " ", textAt(t, cv, 2, 1))

	drawArtTile(cv, &layout.Rect{Col: 0, Row: 0, Width: 4, Height: 3}, nil)
	assert.Equal(t, under, cv.StyleAt(0, 0), "a nil tile draws nothing")
}

// TestArtTilesDrawn covers each art tile of the 120x36 boards drawing the known cover once it
// has loaded, as [art.Render] draws it at the tile's size over the panel's surface: the player's
// 8x4 cover in the Now playing panel, the 32x16 cover of the Now playing view, the 16x8 cover of
// the album detail, and the 16x8 covers of the Albums grid's cards, where an album without a
// cover keeps the placeholder.
func TestArtTilesDrawn(t *testing.T) {
	t.Parallel()

	// tests lists each tile, the keys that show it, and where it starts.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed before the cover loads.
		keys []tea.KeyPressMsg
		// bg is the token of the panel behind the tile.
		bg theme.Token
		// size is the tile's size.
		size tileSize
		// col is the tile's first column.
		col int
		// row is the tile's first row.
		row int
	}{
		{name: "player", keys: nil, bg: theme.Surface, size: playerTile(), col: playerArtCol, row: playerArtRow},
		{
			name: "now playing view", keys: []tea.KeyPressMsg{keyRune('o')}, bg: theme.Background,
			size: nowViewTile(), col: nowViewTileCol, row: panelArtRow,
		},
		{
			name: "album detail", keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}}, bg: theme.Background,
			size: detailTile(), col: panelArtCol, row: panelArtRow,
		},
		{
			name: "album grid", keys: []tea.KeyPressMsg{keyRune('v')}, bg: theme.Background, size: cardTile(),
			col: panelArtCol, row: panelArtRow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := artModel(t, 120, 36, knownCovers(), "gofi", coverSource(t, coverAlbums(3)))
			truecolor(t, m)
			landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))

			for _, key := range tt.keys {
				landing(t, m, key)
			}

			bg, ok := m.palette.Theme.RGB(tt.bg)
			require.True(t, ok)

			cv := m.frame()
			assertTile(t, cv, tt.col, tt.row, art.Render(quadrants(), tt.size.cols, tt.size.rows, art.TrueColor, bg))

			if tt.name == "album grid" {
				assertPlaceholder(t, cv, tt.col+nextCardCol, tt.row, cardTile(), &m.palette)
			}
		})
	}
}

// TestArtTilesPlaceholder covers the player's cover keeping the placeholder: while it loads,
// for an album without a cover, for a radio station, without a loader, under the Terminal theme,
// which draws on the terminal's own colors, and in a terminal of fewer than 256 colors. Only
// the first one asks for the cover.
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
		// wantLoads are the loads the frame asks for.
		wantLoads []string
		// profile is the terminal's color profile.
		profile colorprofile.Profile
		// loader reports whether the model has a loader.
		loader bool
		// land reports whether the loads land before the frame is drawn.
		land bool
	}{
		{
			name: "loading", theme: "gofi", source: sources.LocalKey, album: coverRef, profile: colorprofile.TrueColor,
			loader: true, land: false, wantLoads: nil,
		},
		{
			name: "no cover", theme: "gofi", source: sources.LocalKey, album: bareRef, profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: []string{"local/" + bareRef},
		},
		{
			name: "radio", theme: "gofi", source: sources.RadioKey, album: "", profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: nil,
		},
		{
			name: "no loader", theme: "gofi", source: sources.LocalKey, album: coverRef, profile: colorprofile.TrueColor,
			loader: false, land: true, wantLoads: nil,
		},
		{
			name: "terminal theme", theme: theme.TerminalID, source: sources.LocalKey, album: coverRef,
			profile: colorprofile.TrueColor, loader: true, land: true, wantLoads: nil,
		},
		{
			name: "16 colors", theme: "gofi", source: sources.LocalKey, album: coverRef, profile: colorprofile.ANSI,
			loader: true, land: true, wantLoads: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			covers := knownCovers()

			var loader CoverLoader
			if tt.loader {
				loader = covers
			}

			m := artModel(t, 120, 36, loader, tt.theme, coverSource(t, coverAlbums(0)))
			landing(t, m, tea.ColorProfileMsg{Profile: tt.profile})

			_, cmd := m.Update(stateMsg(playingAlbum(tt.source, tt.album)))
			if tt.land {
				drain(t, m, cmd)
			}

			assertPlaceholder(t, m.frame(), playerArtCol, playerArtRow, playerTile(), &m.palette)
			assert.Equal(t, tt.wantLoads, covers.loads)
		})
	}
}

// TestArtTilesCompact covers the compact layout drawing no cover: an album detail whose cover
// drew at 120x36 shows the art placeholder once the window shrinks to 80x24, and the cover again
// once it grows back, from the tile already drawn.
func TestArtTilesCompact(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	m := artModel(t, 120, 36, covers, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, m)
	landing(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	background, ok := m.palette.Theme.RGB(theme.Background)
	require.True(t, ok)

	cover := art.Render(quadrants(), albumCardWidth, albumCardArtRows, art.TrueColor, background)
	assertTile(t, m.frame(), panelArtCol, panelArtRow, cover)

	landing(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, m.view.shelf.detail, "the album detail stays open")

	// The compact detail's cover starts inside the panel's border, below the header and tabs.
	assertPlaceholder(t, m.frame(), detailArtInset+1, compactTop+1+detailArtInset, detailTile(), &m.palette)

	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	assertTile(t, m.frame(), panelArtCol, panelArtRow, cover)
	assert.Equal(t, []string{"local/" + coverRef}, covers.loads, "the drawn cover is not loaded again")
}

// TestArtTiles256 covers a terminal of 256 colors drawing the cover in the nearest colors of the
// xterm palette, as [art.Render] picks them.
func TestArtTiles256(t *testing.T) {
	t.Parallel()

	m := artModel(t, 120, 36, knownCovers(), "gofi", coverSource(t, coverAlbums(0)))
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))

	surface, ok := m.palette.Theme.RGB(theme.Surface)
	require.True(t, ok)

	cv := m.frame()
	want := art.Render(quadrants(), artWidth, artRows, art.ANSI256, surface)

	assertTile(t, cv, playerArtCol, playerArtRow, want)
	assert.IsType(t, ansi.IndexedColor(0), cv.StyleAt(playerArtCol, playerArtRow).BG)
}

// TestDrawPlaceholders covers a kitty graphics tile: each cell its placeholder naming its row
// and column, in the image's ink over the background the cell had, cut to the area.
func TestDrawPlaceholders(t *testing.T) {
	t.Parallel()

	under := canvas.Style{FG: nil, BG: ansi.BrightBlack}
	tile := &artTile{ink: graphics.ID(0x123456), cells: nil, size: tileSize{cols: 3, rows: 2}, image: 0x123456}

	cv := canvas.New(5, 3, under)
	drawArtTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 2, Height: 5}, tile)

	assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, 1, 1))
	assert.Equal(t, graphics.Placeholder(1, 1), textAt(t, cv, 2, 2))
	assert.Equal(t, " ", textAt(t, cv, 3, 1), "cut to the area")
	assert.Equal(t, canvas.Style{FG: graphics.ID(0x123456), BG: ansi.BrightBlack}, cv.StyleAt(1, 1))
}
