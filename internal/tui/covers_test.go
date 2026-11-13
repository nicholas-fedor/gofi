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

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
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
	// detailArtInset is how far the album detail's cover starts inside its panel's border.
	detailArtInset = 1
)

// wantedOf describes the tiles a model's frame shows as their album refs and sizes, in order.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - []string: each tile as its album ref, a space and its width in cells divided by 8.
func wantedOf(m *Model) []string {
	wanted := chrome.Art(m.width, m.height, &m.state, m.view.panelArt)
	out := make([]string, 0, len(wanted))

	for _, want := range wanted {
		out = append(out, want.Album+" "+string(rune('0'+want.Size.Cols/8)))
	}

	return out
}

// TestWantedArt covers the art tiles each frame shows. In the full layout, those are the player's
// cover and the cover in the main panel. The main panel shows the cover of the Now playing view, of
// the album detail, or of every loaded album card in the grid. The album list, the Search view and
// the Settings view show none. Nothing current shows no player cover. The compact and mini layouts
// show no cover at all, whatever view is open.
func TestWantedArt(t *testing.T) {
	t.Parallel()

	// tests lists each window size, keys and playback, and the tiles the frame shows.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed.
		keys []tea.KeyPressMsg
		// want describes the tiles, each as its album ref, a space and its width in cells over 8.
		want []string
		// width is the window width.
		width int
		// height is the window height.
		height int
		// idle reports whether nothing plays.
		idle bool
	}{
		{name: "full layout", width: 120, height: 36, want: []string{coverRef + " 1"}},
		{name: "nothing playing", width: 120, height: 36, idle: true, want: []string{}},
		{name: "compact layout", width: 80, height: 24, want: []string{}},
		{name: "mini layout", width: 60, height: 12, want: []string{}},
		{
			name: "now playing view", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('o')},
			want: []string{coverRef + " 1", coverRef + " 4"},
		},
		{
			name: "compact now playing view", width: 80, height: 24, keys: []tea.KeyPressMsg{keyRune('o')},
			want: []string{},
		},
		{
			name: "compact album detail", width: 80, height: 24, keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}},
			want: []string{},
		},
		{
			name: "album detail", width: 120, height: 36, keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}},
			want: []string{coverRef + " 1", coverRef + " 2"},
		},
		{
			name: "album grid", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('v')},
			want: []string{coverRef + " 1", coverRef + " 2", bareRef + " 2", "Filler\x1fx 2"},
		},
		{
			name: "search", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('/')},
			want: []string{coverRef + " 1"},
		},
		{
			name: "settings", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune(',')},
			want: []string{coverRef + " 1"},
		},
		{
			name: "queue", width: 120, height: 36, keys: []tea.KeyPressMsg{tabPress(panelview.TabQueue)},
			want: []string{coverRef + " 1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := artModel(t, tt.width, tt.height, nil, "gofi", coverSource(t, coverAlbums(1)))

			if !tt.idle {
				landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
			}

			for _, key := range tt.keys {
				landing(t, m, key)
			}

			assert.Equal(t, tt.want, wantedOf(m))
		})
	}
}

// TestWantedArtGridScroll covers the grid's covers following its scroll position: the cards of
// the rows in view, whose albums have loaded.
func TestWantedArtGridScroll(t *testing.T) {
	t.Parallel()

	m := artModel(t, 120, 36, nil, "gofi", coverSource(t, coverAlbums(30)))
	landing(t, m, keyRune('v'))

	cols, rows := m.view.albums.GridSize()
	require.Positive(t, cols*rows)
	assert.Len(t, chrome.Art(m.width, m.height, &m.state, m.view.panelArt), cols*rows, "a full grid shows a cover per card")
	assert.Equal(t, coverRef, chrome.Art(m.width, m.height, &m.state, m.view.panelArt)[0].Album)

	for range rows {
		landing(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	wanted := chrome.Art(m.width, m.height, &m.state, m.view.panelArt)
	require.NotEmpty(t, wanted)
	assert.NotEqual(t, coverRef, wanted[0].Album, "the first row scrolled away")
	assert.Equal(t, theme.Background, wanted[0].BG)
}

// TestLoadArt covers loading the covers a frame shows:
//   - each from its album's source, once while it loads and not again once drawn.
//   - an album without a cover, not again either.
//   - a source the TUI does not list, or one without covers, never.
//   - a model without a loader, which asks for nothing.
func TestLoadArt(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	src := coverSource(t, coverAlbums(0))
	m := artModel(t, 120, 36, covers, "gofi", src)
	truecolor(t, m)

	_, cmd := m.Update(live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	require.NotNil(t, cmd)

	_, again := m.Update(live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	assert.Nil(t, again, "a cover in flight is not asked for again")

	drain(t, m, cmd)
	assert.Equal(t, []string{"local/" + coverRef}, covers.loads)
	assert.Same(t, src.Art, covers.srcs[0], "the cover comes from the album's own source")

	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, bareRef)))
	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, bareRef)))
	assert.Equal(t, []string{"local/" + coverRef, "local/" + bareRef}, covers.loads,
		"a drawn cover and an album without one are not loaded again")

	landing(t, m, live.StateMsg(playingAlbum("subsonic:3", coverRef)))
	assert.Len(t, covers.loads, 2, "a source the TUI does not list has no covers")

	bare := coverSource(t, coverAlbums(0))
	bare.Art = nil
	none := artModel(t, 120, 36, covers, "gofi", bare)
	truecolor(t, none)
	landing(t, none, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	assert.Len(t, covers.loads, 2, "a source without covers keeps the placeholder")

	unloaded := artModel(t, 120, 36, nil, "gofi", src)
	truecolor(t, unloaded)
	assert.Nil(t, unloaded.loadArt())
}

// TestArtTilesDrawn covers each art tile of the 120x36 boards drawing the known cover once it has
// loaded. [artwork.Render] draws it at the tile's size over the panel's surface. The tiles are:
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
		// keys are the keys pressed before the cover loads.
		keys []tea.KeyPressMsg
		// bg is the token of the panel behind the tile.
		bg theme.Token
		// size is the tile's size.
		size artwork.TileSize
		// col is the tile's first column.
		col int
		// row is the tile's first row.
		row int
	}{
		{name: "player", keys: nil, bg: theme.Surface, size: chrome.PlayerTile(), col: playerArtCol, row: playerArtRow},
		{
			name: "now playing view", keys: []tea.KeyPressMsg{keyRune('o')}, bg: theme.Background,
			size: nowplaying.Tile(), col: nowViewTileCol, row: panelArtRow,
		},
		{
			name: "album detail", keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}}, bg: theme.Background,
			size: detail.Tile(), col: panelArtCol, row: panelArtRow,
		},
		{
			name: "album grid", keys: []tea.KeyPressMsg{keyRune('v')}, bg: theme.Background, size: grid.CardTile(),
			col: panelArtCol, row: panelArtRow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := artModel(t, 120, 36, knownCovers(), "gofi", coverSource(t, coverAlbums(3)))
			truecolor(t, m)
			landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))

			for _, key := range tt.keys {
				landing(t, m, key)
			}

			bg, ok := m.palette.Theme.RGB(tt.bg)
			require.True(t, ok)

			cv := m.frame()
			assertTile(t, cv, tt.col, tt.row, artwork.Render(quadrants(), tt.size.Cols, tt.size.Rows, artwork.TrueColor, bg))

			if tt.name == "album grid" {
				assertPlaceholder(t, cv, tt.col+nextCardCol, tt.row, grid.CardTile(), &m.palette)
			}
		})
	}
}

// TestArtTilesPlaceholder covers the player's cover keeping the placeholder:
//   - while it loads.
//   - for an album without a cover.
//   - for a radio station.
//   - without a loader.
//   - under the Terminal theme, which draws on the terminal's own colors.
//   - in a terminal of fewer than 256 colors.
//
// Only the first one asks for the cover.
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
			name: "loading", theme: "gofi", source: source.LocalKey, album: coverRef, profile: colorprofile.TrueColor,
			loader: true, land: false, wantLoads: nil,
		},
		{
			name: "no cover", theme: "gofi", source: source.LocalKey, album: bareRef, profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: []string{"local/" + bareRef},
		},
		{
			name: "radio", theme: "gofi", source: source.RadioKey, album: "", profile: colorprofile.TrueColor,
			loader: true, land: true, wantLoads: nil,
		},
		{
			name: "no loader", theme: "gofi", source: source.LocalKey, album: coverRef, profile: colorprofile.TrueColor,
			loader: false, land: true, wantLoads: nil,
		},
		{
			name: "terminal theme", theme: theme.TerminalID, source: source.LocalKey, album: coverRef,
			profile: colorprofile.TrueColor, loader: true, land: true, wantLoads: nil,
		},
		{
			name: "16 colors", theme: "gofi", source: source.LocalKey, album: coverRef, profile: colorprofile.ANSI,
			loader: true, land: true, wantLoads: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			covers := knownCovers()

			var loader artwork.CoverLoader
			if tt.loader {
				loader = covers
			}

			m := artModel(t, 120, 36, loader, tt.theme, coverSource(t, coverAlbums(0)))
			landing(t, m, tea.ColorProfileMsg{Profile: tt.profile})

			_, cmd := m.Update(live.StateMsg(playingAlbum(tt.source, tt.album)))
			if tt.land {
				drain(t, m, cmd)
			}

			assertPlaceholder(t, m.frame(), playerArtCol, playerArtRow, chrome.PlayerTile(), &m.palette)
			assert.Equal(t, tt.wantLoads, covers.loads)
		})
	}
}

// TestArtTilesCompact covers the compact layout drawing no cover. An album detail whose cover drew
// at 120x36 shows the art placeholder once the window shrinks to 80x24. It shows the cover again
// once the window grows back, from the tile already drawn.
func TestArtTilesCompact(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	m := artModel(t, 120, 36, covers, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, m)
	landing(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	background, ok := m.palette.Theme.RGB(theme.Background)
	require.True(t, ok)

	cover := artwork.Render(quadrants(), grid.CardTile().Cols, grid.CardTile().Rows, artwork.TrueColor, background)
	assertTile(t, m.frame(), panelArtCol, panelArtRow, cover)

	landing(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.True(t, detailShows(&m.view), "the album detail stays open")

	// The compact detail's cover starts inside the panel's border, below the header and tabs.
	assertPlaceholder(t, m.frame(), detailArtInset+1, compactTop+1+detailArtInset, detail.Tile(), &m.palette)

	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	assertTile(t, m.frame(), panelArtCol, panelArtRow, cover)
	assert.Equal(t, []string{"local/" + coverRef}, covers.loads, "the drawn cover is not loaded again")
}

// TestArtTiles256 covers a terminal of 256 colors drawing the cover in the nearest colors of the
// xterm palette, as [artwork.Render] picks them.
func TestArtTiles256(t *testing.T) {
	t.Parallel()

	m := artModel(t, 120, 36, knownCovers(), "gofi", coverSource(t, coverAlbums(0)))
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))

	surface, ok := m.palette.Theme.RGB(theme.Surface)
	require.True(t, ok)

	cv := m.frame()
	want := artwork.Render(quadrants(), artWidth, artRows, artwork.ANSI256, surface)

	assertTile(t, cv, playerArtCol, playerArtRow, want)
	assert.IsType(t, ansi.IndexedColor(0), cv.StyleAt(playerArtCol, playerArtRow).BG)
}

// kittyModel returns a model that draws covers with kitty graphics in truecolor, its terminal
// having answered the probe with a 10 by 20 pixel cell.
//
// Parameters:
//   - t: the test.
//   - themeName: the ui.theme setting, such as gofi or terminal.
//
// Returns:
//   - *Model: the model, 120 by 36 cells.
func kittyModel(t *testing.T, themeName string) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{coverSource(t, coverAlbums(0))}, Themes: themes, Theme: themeName, Appearance: "dark",
		Log: zerolog.Nop(), Covers: knownCovers(), CoverArt: "kitty",
	})

	m.Update(tea.EnvMsg{})
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.Update(uv.PrimaryDeviceAttributesEvent{62})
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	return m
}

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

// TestKittyCovers covers a cover drawn with kitty graphics through the model:
//   - the load uploads the picture once.
//   - the player's tile draws its placeholders over the placeholder's background.
//   - a resize asks the cell size again.
//   - a cell size that changes draws the cover again at the new size.
//   - quitting deletes every image once.
func TestKittyCovers(t *testing.T) {
	t.Parallel()

	m := kittyModel(t, "gofi")

	upload := collect(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	require.Contains(t, upload, "a=T")
	require.NotNil(t, m.view.artwork.Playing(&m.state, chrome.PlayerTile(), m.palette.Theme.Color(theme.Surface)))

	cv := m.frame()
	assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, playerArtCol, playerArtRow))
	assert.Equal(t, graphics.Placeholder(3, 7), textAt(t, cv, playerArtCol+7, playerArtRow+3))
	assert.Equal(t, m.palette.Theme.Color(theme.ArtPlaceholder), cv.StyleAt(playerArtCol, playerArtRow).BG)

	assert.Empty(t, collect(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef))), "an uploaded cover is not sent again")

	again := collect(t, m, tea.WindowSizeMsg{Width: 121, Height: 36})
	assert.Equal(t, graphics.CellQuery, again, "a resize asks the cell size again")

	assert.Contains(t, collect(t, m, uv.CellSizeEvent{Width: 12, Height: 24}), "a=T", "the new size is drawn")

	assert.Contains(t, m.Farewell(), "a=d")
	assert.Empty(t, m.Farewell(), "every image is deleted once")
	assert.Empty(t, (&Model{}).Farewell(), "no covers")
}

// The columns and row of the 120x36 player's shuffle and repeat icons, from the boards.
const (
	// shuffleIconCol is the shuffle icon's first column.
	shuffleIconCol = 48
	// repeatIconCol is the repeat icon's first column.
	repeatIconCol = 69
	// modeIconRow is the row of the controls.
	modeIconRow = 32
)

// TestModeIconPictures covers the player drawing the placeholders of the shuffle and repeat
// pictures in place of their glyphs, on a kitty graphics screen.
func TestModeIconPictures(t *testing.T) {
	t.Parallel()

	m := kittyModel(t, "gofi")
	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, "")))

	cv := m.frame()
	for _, col := range []int{shuffleIconCol, repeatIconCol} {
		assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, col, modeIconRow), "column %d", col)
		assert.Equal(t, graphics.Placeholder(0, 1), textAt(t, cv, col+1, modeIconRow), "column %d", col+1)
	}
}

// TestModeIconsWithoutPictures covers screens the icons keep their glyphs on: one drawn in half
// blocks, and one in the Terminal theme, whose colors the terminal sets.
func TestModeIconsWithoutPictures(t *testing.T) {
	t.Parallel()

	blocks := artModel(t, 120, 36, nil, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, blocks)
	landing(t, blocks, live.StateMsg(playingAlbum(source.LocalKey, "")))
	assert.Equal(t, style.GlyphShuffle, textAt(t, blocks.frame(), shuffleIconCol, modeIconRow))

	terminal := kittyModel(t, "terminal")
	landing(t, terminal, live.StateMsg(playingAlbum(source.LocalKey, "")))
	assert.Equal(t, style.GlyphShuffle, textAt(t, terminal.frame(), shuffleIconCol, modeIconRow))
}

// TestCoverArtSetting covers ui.cover_art changing while gofi runs reaching the covers. The blocks
// mode draws blocks without asking the terminal. A forced mode asks it and takes over once it
// answers.
func TestCoverArtSetting(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	_, cmd := m.Update(live.CoverArtMsg{Mode: "blocks"})
	assert.Nil(t, cmd, "no environment yet")

	_, cmd = m.Update(tea.EnvMsg{"TERM=xterm-ghostty"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, m.view.artwork.Protocol())

	m.Update(live.CoverArtMsg{Mode: "sixel"})
	m.Update(uv.PrimaryDeviceAttributesEvent{62})
	assert.Equal(t, graphics.Sixel, m.view.artwork.Protocol())
}

// TestCoverArtOption covers the model starting in the mode its options give.
func TestCoverArtOption(t *testing.T) {
	t.Parallel()

	m := newModel(t.Context(), nil, &modelOptions{CoverArt: "blocks", Log: zerolog.Nop()})

	_, cmd := m.Update(tea.EnvMsg{"TERM=xterm-kitty"})
	assert.Nil(t, cmd, "blocks asks the terminal nothing")
	assert.Equal(t, graphics.Blocks, m.view.artwork.Protocol())
}

// TestGraphicsMsgWithoutArtwork covers a model drawing no covers leaving the messages alone.
func TestGraphicsMsgWithoutArtwork(t *testing.T) {
	t.Parallel()

	m := &Model{}

	_, ok := m.graphicsMsg(tea.EnvMsg{})
	assert.False(t, ok)

	_, ok = m.graphicsMsg(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	assert.False(t, ok)
}

// TestAskCellSize covers asking the cell size again: only after a resize, and only while covers
// draw as kitty graphics.
func TestAskCellSize(t *testing.T) {
	t.Parallel()

	resize := tea.WindowSizeMsg{Width: 120, Height: 36}
	m := kittyModel(t, "gofi")

	assert.Nil(t, m.askCellSize(tea.KeyPressMsg{}))

	raw, ok := m.askCellSize(resize)().(tea.RawMsg)
	require.True(t, ok)
	assert.Equal(t, graphics.CellQuery, raw.Msg)

	assert.Nil(t, (&Model{}).askCellSize(resize), "no covers")
}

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

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{coverSource(t, coverAlbums(0))}, Themes: themes, Theme: "gofi", Appearance: "dark",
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

	_, cmd := m.Update(m.sixel.Due())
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

// TestSixelCovers covers a cover drawn as sixel through the model:
//   - the player's tile reserves its cells and places the image, beside the player's shuffle and
//     repeat icons.
//   - a paint draws it at the tile's cell after the frame.
//   - the same frame again paints nothing.
//   - a resize paints again, since the screen is redrawn whole.
func TestSixelCovers(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, false)

	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))

	cv := m.frame()
	assert.Equal(t, "\u2800", textAt(t, cv, playerArtCol, playerArtRow), "the blank a sixel image is drawn over")
	shown := m.sixel.Shown()
	require.Len(t, shown, 3, "the cover, then the shuffle and repeat icons")
	assert.Equal(t, canvas.Picture{
		Tag: shown[0].Tag, Col: playerArtCol, Row: playerArtRow, Width: artWidth, Height: artRows,
	}, shown[0])

	for i, col := range []int{48, 69} {
		icon := shown[1+i]
		assert.Equal(t, canvas.Picture{Tag: icon.Tag, Col: col, Row: 32, Width: artwork.ModeIconWidth, Height: 1}, icon)
	}

	paint := paintOf(t, m)
	at := "\x1b7" + ansi.CursorPosition(playerArtCol+1, playerArtRow+1) + "\x1bP0;1q\"1;1;80;78"
	assert.True(t, strings.HasPrefix(paint, at), "8x4 cells of 10x20, %.40q", paint)
	assert.True(t, strings.HasSuffix(paint, "\x1b8"))

	m.Update(live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	assert.Nil(t, m.planSixels(nil), "the same frame plans nothing")

	due := m.sixel.Due()
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	assert.NotEqual(t, due, m.sixel.Due(), "a resize plans a paint")
}

// TestSixelStalePaint covers a paint that a later one replaced drawing nothing, and the paint of
// a frame that places no image being dropped.
func TestSixelStalePaint(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, false)

	landing(t, m, live.StateMsg(playingAlbum(source.LocalKey, coverRef)))
	require.NotEmpty(t, m.sixel.Shown())

	stale := m.sixel.Due()

	m.sixel.Show(nil)
	assert.Nil(t, m.planSixels(nil), "a frame without images plans no paint")
	assert.Nil(t, m.sixel.Paint(stale), "a stale paint")
	assert.Nil(t, m.sixel.Paint(m.sixel.Due()), "nothing to draw")
}

// TestSixelCovered covers the help overlay over the Albums grid. The frame leaves out the covers
// the overlay lies over, so no paint draws them over it. They come back once it closes.
func TestSixelCovered(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, true)

	landing(t, m, keyRune('2'))
	landing(t, m, keyRune('v'))
	require.NotEmpty(t, m.sixel.Shown(), "the grid's covers")
	require.NotNil(t, m.pointer.zones, "the mouse's zones are kept too")

	shown := len(m.sixel.Shown())

	landing(t, m, keyRune('?'))
	assert.Less(t, len(m.sixel.Shown()), shown, "the covers under the overlay")

	landing(t, m, keyRune('?'))
	assert.Len(t, m.sixel.Shown(), shown)
}
