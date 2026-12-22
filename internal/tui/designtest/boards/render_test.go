// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	designsettings "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Rows and columns of the frames the tests read.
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

// templateData is the data directory of a session whose store is migrated, which [TestMain] makes
// and each design board's session starts as a copy of.
var templateData string

// templateRunner runs the tests after it makes the data directory every board's session copies. The
// copy is already migrated, and each board skips the migrations.
type templateRunner struct {
	// m runs the tests.
	m *testing.M
}

// Run makes the template's data directory, runs the tests, and removes the directory.
//
// Returns:
//   - int: the tests' exit code, or 1 when the template cannot be made.
func (r templateRunner) Run() int {
	dir, err := os.MkdirTemp("", "gofi-boards-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	defer func() { _ = os.RemoveAll(dir) }()

	sess, err := session.Open(context.Background(), dir)
	if err == nil {
		err = sess.Close()
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	templateData = dir

	return r.m.Run()
}

// TestMain runs the tests away from the real home directory and the desktop's session bus, over a
// template session each board copies.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(templateRunner{m: m}))
}

// TestRenderMatchesDesign covers the TUI reproducing each plain-text design board under
// internal/tui/testdata/design at the board's own size.
//
// The rig builds each board as the whole TUI over fakes and reads the frame it draws.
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

			board := strings.TrimSuffix(filepath.Base(file), ".txt")
			skipForeign(t, board, want)

			build := designBoard(t, board)

			synctest.Test(t, func(t *testing.T) {
				frame := build(t, board, width, height).Screen().Frame()
				assert.Equal(t, want, designtest.Slashes(frame.Plain()))
			})
		})
	}
}

// skipForeign skips a board that shows what only Linux has:
//   - the dialogs that name the system's keyring and its browsers.
//   - on Windows, the boards with a folder that is no absolute path there.
//
// Parameters:
//   - t: the board's test.
//   - board: the board's name.
//   - want: the board's text.
func skipForeign(t *testing.T, board, want string) {
	t.Helper()

	linuxWords := []string{"flow-keyring-unavailable-120x36", "flow-add-youtube-120x36-browser-menu"}
	if runtime.GOOS != "linux" && slices.Contains(linuxWords, board) {
		t.Skip("the board has the words of Linux")
	}

	if runtime.GOOS == "windows" && strings.Contains(want, designsettings.BoardNASFolder) {
		t.Skip("the board has a folder of Linux")
	}
}

// flacState is the history state played from FLAC files at 16 bits and 44.1 kHz.
//
// Returns:
//   - playback.State: the state.
func flacState() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Format = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0}
	}

	return st
}

// detailState is the history state whose Mezzanine tracks have the Refs of the album detail
// board's tracks. With them the detail marks the playing track.
//
// Returns:
//   - playback.State: the state.
func detailState() playback.State {
	st := designtest.HistoryState()
	tracks := library.DetailTracks()

	for i := range min(len(tracks), len(st.Queue)) {
		st.Queue[i].Item.Ref = tracks[i].Ref
	}

	return st
}

// stateFor returns the playback state a design board shows, which the file's name chooses:
//   - the Queue board's own queue.
//   - the Radio board's station streaming.
//   - nothing queued on the first run board.
//   - the Now playing board's track with its format and ReplayGain.
//   - the history state for the other boards of the full layout. It plays from Navidrome where the
//     Now playing panel names it, from Liked Music on YouTube for the YouTube boards, and from FLAC
//     files for the 200x50 boards. It has the Refs the Artists and Tracks boards mark the playing
//     track by.
//   - the design state for the rest.
//
// The Playlists boards and the board of a playlist's detail play from Liked Music, but the
// Navidrome board plays from Trip Hop Essentials on Navidrome. The loading boards show the
// Playlists board's video and the 37x5 mini player's track opening from their start.
//
// Parameters:
//   - file: the path of the board's file.
//
// Returns:
//   - playback.State: the state.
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
	case strings.HasPrefix(board, "queue-120x36"), board == "help-overlay-120x36-queue":
		return designtest.QueueState()
	case board == "now-playing-120x36", board == "help-overlay-120x36-now-playing":
		return designtest.NowPlayingState()
	case board == "notifications-errors-120x36", board == "notifications-sliding-120x36":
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
	case board == "tracks-120x36-sleep-menu":
		// A sleep timer that runs out 24 minutes after the boards' time.
		st := library.TracksPlayback()
		st.Sleep = sleep.In(library.BoardNow(), 24*time.Minute)

		return st
	case strings.HasPrefix(board, "tracks-120x36"):
		return library.TracksPlayback()
	case strings.HasPrefix(board, "album-detail-120x36") && board != "album-detail-120x36-discs":
		return detailState()
	case board == "playlist-detail-120x36-gofi", board == "playlist-detail-120x36-rename",
		board == "playlist-detail-120x36-delete", board == "playlist-detail-120x36-context-menu":
		return playlists.LateNightPlayback()
	case strings.HasPrefix(board, "radio-120x36"), board == "help-overlay-120x36-radio":
		return radiotest.ScreenPlayback()
	case board == "playlists-120x36-navidrome":
		return playlists.TripHopPlayback(designtest.ServerKey)
	case board == "playlists-120x36-plex":
		return playlists.TripHopPlayback(boardPlexKey)
	case board == "playlist-detail-120x36-read-only":
		return playlists.RoadTripPlayback()
	case board == "playlist-detail-120x36-navidrome", board == "playlist-detail-120x36-add-to-playlist":
		return playlists.TripHopListPlayback()
	case board == "playlists-120x36-soundcloud", board == "search-120x36-soundcloud":
		return soundcloudBoardPlayback()
	case strings.Contains(board, "youtube"), strings.HasPrefix(board, "playlist"),
		board == "help-overlay-120x36-playlists":
		return playlists.YouTubePlayback()
	case strings.Contains(board, "120x36") || strings.Contains(board, "200x50"):
		return designtest.HistoryState()
	default:
		return designtest.State()
	}
}

// boardRows builds the Albums board of the full layout at a size and returns its plain rows.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the frame's width in cells.
//   - height: the frame's height in cells.
//
// Returns:
//   - []string: the rows.
func boardRows(t *testing.T, width, height int) []string {
	t.Helper()

	return buildOf(t, "albums-120x36-playing")(t, "albums-120x36-playing", width, height).Lines()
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

			synctest.Test(t, func(t *testing.T) {
				rows := boardRows(t, tt.width, tt.height)
				top := []rune(rows[fullTop])
				bottom := tt.height - nowPlayingRows

				assert.Equal(t, '/', []rune(rows[0])[tt.slash])
				assert.Equal(t, "╭─ Library ────────────╮╭─ Albums 1,046 ─", string(top[:41]))
				assert.Equal(t, '╮', top[tt.panelRight])
				assert.Equal(t, tt.upNext, strings.Contains(rows[fullTop], "Up next 12 · 1 h 5 min"))
				assert.Equal(t, "│  ⛭ Settings          │", string([]rune(rows[bottom-2])[:layout.SidebarWidth]))
				assert.True(t, strings.HasPrefix(rows[bottom], "╭─ Now playing ─"), "row %d", bottom)
				assert.True(t, strings.HasSuffix(rows[bottom], " Next ─╮"), "row %d", bottom)
				assert.True(t, strings.HasPrefix(rows[tt.height-1], "╰──"))
			})
		})
	}
}

// TestFullColors covers the backgrounds of the full layout from the 120x36 board. The surface is
// behind the header, the sidebar, and the Now playing panel, and the darker background is inside
// the main panel.
func TestFullColors(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		pal := designtest.Palette(t)
		rows := buildOf(t, "albums-120x36-playing")(t, "albums-120x36-playing", 120, 36).Rows()

		surface := designtest.SGR(pal.Style(theme.Text, theme.Surface, false))

		assert.Contains(t, rows[0], surface+"  ", "the header")
		assert.Contains(t, rows[20], surface+strings.Repeat(" ", layout.SidebarWidth-style.BorderCells), "inside the sidebar")
		assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Background, false)), designtest.StyleAt(t, rows[20], "Hounds of Love"),
			"inside the main panel")
		assert.Contains(t, rows[20], designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false))+"│", "the main panel has focus")
		assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Background, true)), designtest.StyleAt(t, rows[1], " Albums"))
	})
}
