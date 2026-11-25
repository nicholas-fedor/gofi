// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
)

// Rows and columns of the frames the tests read, as the 80x24, 120x36 and 200x50 boards place
// them.
const (
	// fullTop is the full layout's first row below the header.
	fullTop = 1
	// nowPlayingRows is the height of the full layout's Now playing panel.
	nowPlayingRows = 6
	// upNextWidth is the width of the Up next panel.
	upNextWidth = 40
	// artWidth is the width of the Now playing panel's cover art.
	artWidth = 8
)

// TestRenderMatchesDesign covers render reproducing each plain-text design board under
// testdata/design at the board's own size. A flow board's dialog is drawn over the board it shows
// over.
func TestRenderMatchesDesign(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "design", "*.txt"))
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()

			want := designFrame(t, file)
			lines := strings.Split(want, "\n")
			width, height := len([]rune(lines[0])), len(lines)

			st := stateFor(file)
			vw := designView(t, file)
			got := render(width, height, &st, &vw, designtest.Palette(t)).Plain()

			assert.Equal(t, want, got)
		})
	}
}

// render draws one frame of a board's TUI state of the given size on a new canvas, with the help
// overlay over it while it shows. Only the full layout draws album covers.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//   - st: the playback state to show.
//   - vw: the board's TUI state.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the frame.
func render(width, height int, st *playback.State, vw *boardView, pal *style.Palette) *canvas.Canvas {
	return draw(width, height, st, vw.regions(), pal)
}

// draw draws one frame of the given size of a screen's regions on a new canvas.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//   - st: the playback state to show.
//   - regions: the regions of the screen.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the frame.
func draw(width, height int, st *playback.State, regions *frame.Regions, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.Base)

	frame.Draw(cv, regions.Values(st, layout.For(width, height), pal), pal)

	return cv
}

// flacState is the history state played from FLAC files at 16 bits and 44.1 kHz, as the 200x50
// boards' format line shows it.
func flacState() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Format = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0}
	}

	return st
}

// detailState is the history state whose Mezzanine tracks carry the Refs the album detail
// board's tracks have, so the detail marks the playing track.
func detailState() playback.State {
	st := designtest.HistoryState()
	tracks := library.DetailTracks()

	for i := range min(len(tracks), len(st.Queue)) {
		st.Queue[i].Item.Ref = tracks[i].Ref
	}

	return st
}

// stateFor returns the playback state a design board shows, chosen by its file name:
//   - the Queue board's own queue.
//   - the Radio board's station streaming.
//   - nothing queued on the first run board.
//   - the Now playing board's track with its format and ReplayGain.
//   - the history state for the other boards of the full layout. It plays from Navidrome where the
//     Now playing panel names it. The YouTube boards play it from Liked Music on YouTube, and the
//     200x50 boards from FLAC files. It carries the Refs the Artists and Tracks boards mark the
//     playing track by.
//   - the design state for the rest.
//
// The Playlists boards and the playlist detail board play from Liked Music, but the Navidrome board
// plays from Trip Hop Essentials on Navidrome. The loading boards show the Playlists board's video
// and the 37x5 mini player's track opening from their start.
func stateFor(file string) playback.State {
	board := strings.TrimSuffix(filepath.Base(file), ".txt")

	switch {
	case board == "playlists-120x36-loading":
		// The video opens from its start.
		st := playlists.YouTubePlayback()
		st.Loading, st.Position = true, 0

		return st
	case board == "mini-37x5-loading":
		st := designtest.State()
		st.Loading, st.Position = true, 0

		return st
	case board == "queue-120x36":
		return designtest.QueueState()
	case board == "now-playing-120x36":
		return designtest.NowPlayingState()
	case board == "notifications-errors-120x36":
		st := designtest.HistoryState()
		st.Status = playback.StatusPaused

		return st
	case strings.HasPrefix(board, "sources-120x36"), strings.HasPrefix(board, "settings-"),
		board == "search-120x36-single-source", strings.HasPrefix(board, "flow-"),
		board == "help-overlay-120x36-sources":
		return designtest.ServerState()
	case board == "first-run-120x36":
		return firstRunState()
	case strings.Contains(board, "200x50"):
		return flacState()
	case strings.HasPrefix(board, "artists-120x36"):
		return library.ArtistsPlayback()
	case strings.HasPrefix(board, "tracks-120x36"):
		return library.TracksPlayback()
	case strings.HasPrefix(board, "album-detail-120x36") && board != "album-detail-120x36-discs":
		return detailState()
	case board == "playlist-detail-120x36-gofi", board == "playlist-detail-120x36-rename",
		board == "playlist-detail-120x36-delete":
		return playlists.LateNightPlayback()
	case strings.HasPrefix(board, "radio-120x36"):
		return radiotest.ScreenPlayback()
	case board == "playlists-120x36-navidrome":
		return playlists.ServerPlaylistPlayback()
	case board == "playlists-120x36-soundcloud", board == "search-120x36-soundcloud":
		return soundcloudBoardPlayback()
	case strings.Contains(board, "youtube"), strings.HasPrefix(board, "playlist"):
		return playlists.YouTubePlayback()
	case strings.Contains(board, "120x36") || strings.Contains(board, "200x50"):
		return designtest.HistoryState()
	default:
		return designtest.State()
	}
}

// boardRows renders the Albums board of the full layout at a size and returns its plain rows.
func boardRows(t *testing.T, width, height int) []string {
	t.Helper()

	st := designtest.HistoryState()
	vw := designView(t, "albums-120x36-playing.txt")

	return strings.Split(render(width, height, &st, &vw, designtest.Palette(t)).Plain(), "\n")
}

// TestFullLayout covers the regions of the full layout at the narrowest and lowest window that gets
// it, at the 120x36 board, on either side of the Up next panel's breakpoint, and at the 200x50
// board. The regions are:
//   - the search box centered on the header.
//   - the sidebar.
//   - the main panel, ending at the right edge or at the Up next panel.
//   - the Now playing panel across the bottom.
func TestFullLayout(t *testing.T) {
	t.Parallel()

	// tests lists a window size with the column of the search box's slash, the last column of
	// the main panel, and whether the Up next panel shows.
	tests := []struct {
		width, height     int
		slash, panelRight int
		upNext            bool
	}{
		{width: 120, height: 28, slash: 39, panelRight: 119, upNext: false},
		{width: 120, height: 36, slash: 39, panelRight: 119, upNext: false},
		{width: 179, height: 40, slash: 68, panelRight: 178, upNext: false},
		{width: 180, height: 40, slash: 69, panelRight: 139, upNext: true},
		{width: 200, height: 50, slash: 79, panelRight: 159, upNext: true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			rows := boardRows(t, tt.width, tt.height)
			top := []rune(rows[fullTop])
			bottom := tt.height - nowPlayingRows

			assert.Equal(t, '/', []rune(rows[0])[tt.slash])
			assert.Equal(t, "╭─ Library ────────────╮╭─ Albums 1,046 ─", string(top[:41]))
			assert.Equal(t, '╮', top[tt.panelRight])
			assert.Equal(t, tt.upNext, strings.Contains(rows[fullTop], "Up next 12 · 65 min"))
			assert.Equal(t, "│  ⚙ Settings          │", string([]rune(rows[bottom-2])[:layout.SidebarWidth]))
			assert.True(t, strings.HasPrefix(rows[bottom], "╭─ Now playing ─"), "row %d", bottom)
			assert.True(t, strings.HasSuffix(rows[bottom], " Next ─╮"), "row %d", bottom)
			assert.True(t, strings.HasPrefix(rows[tt.height-1], "╰──"))
		})
	}
}

// TestFullColors covers the backgrounds of the full layout from the 120x36 board: the surface
// behind the header, the sidebar and the Now playing panel, and the darker background inside
// the main panel.
func TestFullColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.HistoryState()
	vw := designView(t, "albums-120x36-playing.txt")
	rows := strings.Split(render(120, 36, &st, &vw, pal).Render(), "\n")

	surface := designtest.SGR(pal.Style(theme.Text, theme.Surface, false))

	assert.Contains(t, rows[0], surface+"  ", "the header")
	assert.Contains(t, rows[20], surface+strings.Repeat(" ", layout.SidebarWidth-style.BorderCells), "inside the sidebar")
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Background, false)), designtest.StyleAt(t, rows[20], "Hounds of Love"),
		"inside the main panel")
	assert.Contains(t, rows[20], designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false))+"│", "the main panel has focus")
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Background, true)), designtest.StyleAt(t, rows[1], " Albums"))
}

// fullModel builds a model over the three sources of the menu tests, sized to the 120x36 board,
// with the first page of the local files loaded.
func fullModel(t *testing.T) *wiredModel {
	t.Helper()

	m, _ := menuModel(t)
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m
}

// TestFullViews covers the keys 1 to 7 opening each view in the full layout: the main panel and
// the breadcrumb name it, and the sidebar selects it. Key 6 selects the SOURCES header, and key 7
// the Playlists row after Tracks.
func TestFullViews(t *testing.T) {
	t.Parallel()

	m := fullModel(t)

	// tests lists a key with the view it opens and the sidebar row it selects.
	tests := []struct {
		key      rune
		title    string
		selected int
	}{
		{key: '1', title: "Artists", selected: 2},
		{key: '3', title: "Tracks", selected: 4},
		{key: '4', title: "Playlists", selected: 5},
		{key: '5', title: "Queue", selected: 6},
		{key: '6', title: "Radio", selected: 7},
		{key: '7', title: "Sources", selected: 9},
		{key: '2', title: "Albums", selected: 3},
	}

	for _, tt := range tests {
		send(m, keyRune(tt.key))

		rows := strings.Split(plainFrame(m), "\n")

		assert.Contains(t, rows[0], "gofi › "+tt.title, "key %c", tt.key)
		assert.Contains(t, rows[fullTop], "╮╭─ "+tt.title+" ", "key %c", tt.key)

		for row := fullTop + 1; row <= 9; row++ {
			assert.Equal(t, row == tt.selected, strings.HasPrefix(rows[row], "│▎"), "key %c, row %d", tt.key, row)
		}
	}

	assert.Equal(t, panelview.TabAlbums, m.Panel.Tabs().Current())
}

// TestFullListRows covers the Albums list of the full layout paging by the 25 rows its panel
// shows, as the 120x36 board does, rather than by the 13 of the compact layout.
func TestFullListRows(t *testing.T) {
	t.Parallel()

	m := fullModel(t)
	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})

	assert.Equal(t, 25, m.Views.Albums.Cursor(), "the 25 rows the Albums panel lists at 120x36")
	assert.Contains(t, plainFrame(m), "2–26 of 40", "the cursor on row 26 scrolls the 25 rows by one")
}

// TestFullMenu covers the source menu in the full layout:
//   - ctrl+s hangs it under the named source picker of the wide Albums panel.
//   - the sidebar lists the sources with the active one selected.
//   - enter makes another source active in both.
//   - a resize keeps the menu open only while the layout still draws the main panel.
func TestFullMenu(t *testing.T) {
	t.Parallel()

	m := fullModel(t)
	send(m, ctrlKey('s'))
	require.True(t, m.Views.Albums.Menu())

	rows := strings.Split(plainFrame(m), "\n")
	top := []rune(rows[fullTop])

	assert.Equal(t, "source Local ▾ · sort Recently added ▾", string(top[79:117]))
	assert.Equal(t, '╭', []rune(rows[2])[82], "the menu's names line up under Local")
	assert.Equal(t, "│ ● Local     40 │", string([]rune(rows[3])[82:100]), "a count takes the cells of 1,046")
	assert.True(t, strings.HasPrefix(rows[10], "│▎ ● Local"), "the sidebar selects the active source")

	send(m, keyRune('j'))
	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	rows = strings.Split(plainFrame(m), "\n")

	assert.False(t, m.Views.Albums.Menu())
	assert.Contains(t, rows[fullTop], "source server 1 ▾")
	assert.True(t, strings.HasPrefix(rows[10], "│  ● Local"))
	assert.True(t, strings.HasPrefix(rows[11], "│▎ ● server 1"), "the sidebar selects the new source")

	send(m, ctrlKey('s'))
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 100, Height: 30}))
	assert.True(t, m.Views.Albums.Menu(), "the compact layout keeps the menu")

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 60, Height: 12}))
	assert.False(t, m.Views.Albums.Menu(), "the mini player closes it")
}

// TestFullSearch covers the Search view in the full layout. The search key opens it in place of the
// main panel, with the input in the centered search box. The sidebar selects no view while it
// shows, and esc goes back to the Albums view.
func TestFullSearch(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	searched(t, m, "boards")

	rows := strings.Split(plainFrame(m), "\n")

	assert.True(t, m.Panel.Cover().Search().Showing())
	assert.Contains(t, rows[0], "gofi › Search")
	assert.Equal(t, "▎/ boards▏", string([]rune(rows[0])[38:48]))
	assert.Contains(t, rows[fullTop], "╮╭─ Search ")
	assert.Equal(t, "│  ◉ Albums          2 │", string([]rune(rows[3])[:layout.SidebarWidth]))

	send(m, keyCode(tea.KeyEscape))

	rows = strings.Split(plainFrame(m), "\n")

	assert.False(t, m.Panel.Cover().Search().Showing())
	assert.Contains(t, rows[fullTop], "╮╭─ Albums ")
	assert.Equal(t, "│▎ ◉ Albums          2 │", string([]rune(rows[3])[:layout.SidebarWidth]))
}
