// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestRenderMatchesDesign covers render reproducing each plain-text design board under
// internal/tui/testdata/design at the board's own size. A flow board's dialog is drawn over the board it shows
// over.
func TestRenderMatchesDesign(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join(designtest.Dir(t), "*.txt"))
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
