// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Sample data of the settings section boards.
const (
	// boardNASFolder is the music folder on a network share the Library board lists.
	boardNASFolder = "/mnt/nas/music"
	// boardDesktop is what the desktop check reports on the Notifications board.
	boardDesktop = "session bus, notifications by dunst 1.12.2"
	// boardAPIKey is a Last.fm API key as long as the one the link board masks.
	boardAPIKey = "0123456789abcdef0123456789abcdef"
)

// settingsSectionBoard sets up the TUI state of the settings section boards and the Scrobbling link
// boards: the Settings view on the board's section, its controls in focus with the cursor on
// the board's row, over the Navidrome player of the Appearance board.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func settingsSectionBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	if !strings.HasPrefix(board, "settings-") || strings.HasPrefix(board, "settings-appearance-120x36") {
		return false
	}

	vw.settings = settingsBoardState(t, board)
	vw.sources = vw.settings.live.sources
	vw.dialog = settingsBoardDialog(t, board)

	return true
}

// settingsBoardState returns the Settings view a settings section board shows.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - *settingsState: the view.
func settingsBoardState(t *testing.T, board string) *settingsState {
	t.Helper()

	state := newBoardRig(t).state
	state.resize(settingsPanelHeight)
	state.live = boardLive(t)

	sections := map[string]struct {
		section settingsSection
		stop    int
	}{
		"playback": {sectionPlayback, 1}, "library": {sectionLibrary, 2}, "sources": {sectionSources, 4},
		"scrobbling": {sectionScrobbling, 2}, "notifications": {sectionNotifications, 0},
		"advanced": {sectionAdvanced, 0},
	}

	name := strings.TrimPrefix(strings.SplitN(board, "-120x36", 2)[0], "settings-")
	at, ok := sections[name]
	require.True(t, ok, "board %s", board)

	state.section, state.listFocus = at.section, false
	state.stops[at.section] = at.stop

	for key, text := range map[string]string{
		replayGainKey: "album", fallbackGainKey: "-6", libraryPathsKey: `["` + filepath.Join(xdg.Home, "Music") +
			`","` + boardNASFolder + `"]`,
	} {
		value := state.values[key]
		value.Text, value.Default = text, false
		state.values[key] = value
	}

	state.links = []scrobble.Status{
		{Service: scrobble.ListenBrainz, User: designtest.BoardUser, Queued: 0, Linked: true},
		{Service: scrobble.Lastfm, User: "", Queued: 0, Linked: false},
	}

	if board == "settings-scrobbling-120x36-link-listenbrainz" {
		state.links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
		state.stops[sectionScrobbling] = 0
	}

	state.desktop = desktopCheck{
		check: doctor.Check{Err: nil, Name: "desktop", Detail: boardDesktop, Warn: ""},
		asked: true, done: true,
	}

	return state
}

// boardLive returns what the settings section boards show that the rest of the model keeps:
// the sources of the Sources board with Jellyfin not checked yet, the music folders kept current
// as the Library board says, the output of a device that names no backend, gofi's directories
// under the home directory, and the info log level.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - settingsLive: the live data.
func boardLive(t *testing.T) settingsLive {
	t.Helper()

	lineup := boardLineup(&designtest.TestedServer{Err: nil, Tests: 0})
	lineup[1].Status = StatusUnchecked

	sources := testSources(t, lineup)
	sources.Watch(&watch.Status{
		Folders: []watch.Folder{
			{Root: filepath.Join(xdg.Home, "Music"), State: watch.FolderWatched},
			{Root: boardNASFolder, State: watch.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	})

	report := newScrobbleState()

	return settingsLive{
		sources: sources, scrobble: &report, links: nil, probe: nil,
		output: audio.Device{Backend: "", Format: "float32", SampleRate: 44100},
		dirs: dirs.Dirs{
			Data: filepath.Join(xdg.Home, ".local", "share", "gofi"), Config: filepath.Join(xdg.Home, ".config", "gofi"),
			Cache: filepath.Join(xdg.Home, ".cache", "gofi"), State: filepath.Join(xdg.Home, ".local", "state", "gofi"),
			Runtime: "",
		},
		logLevel: "info",
	}
}

// settingsBoardDialog returns the dialog a Scrobbling link board shows over the Scrobbling
// board, or nil for the section boards.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil.
func settingsBoardDialog(t *testing.T, board string) dialog.Dialog {
	t.Helper()

	switch board {
	case "settings-scrobbling-120x36-link-listenbrainz":
		dialog := listenbrainzdialog.New(listenbrainzdialog.Deps{Linker: nil, Run: testRun(t)})
		dialog.Paste(designtest.BoardToken)

		return dialog
	case "settings-scrobbling-120x36-link-lastfm":
		dialog := lastfmdialog.New(lastfmdialog.Deps{Parent: t.Context(), Linker: nil, Run: testRun(t)})
		dialog.Paste(boardAPIKey)
		dialog.Key(keymap.NextFocus, "")
		dialog.Paste(boardAPIKey)

		return dialog
	case "settings-scrobbling-120x36-lastfm-authorize":
		dialog, _ := lastfmBoard(t)

		return dialog
	case "settings-scrobbling-120x36-lastfm-linked":
		dialog, wait := lastfmBoard(t)
		dialog.Land(wait())

		return dialog
	default:
		return nil
	}
}

// lastfmBoard returns the Link Last.fm dialog as the board of its wait shows it, through the
// keys a user would give it: the API account typed and the sign-in started, which waits for the
// user to allow gofi.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *lastfmdialog.Dialog: the dialog.
//   - tea.Cmd: the wait, which links the board's account.
func lastfmBoard(t *testing.T) (*lastfmdialog.Dialog, tea.Cmd) {
	t.Helper()

	dialog := lastfmdialog.New(lastfmdialog.Deps{Parent: t.Context(), Linker: designtest.NewLastfm(), Run: testRun(t)})
	dialog.Paste(boardAPIKey)
	dialog.Key(keymap.NextFocus, "")
	dialog.Paste(boardAPIKey)

	start, _ := dialog.Key(keymap.Enter, "")
	require.NotNil(t, start)

	wait, _, ok := dialog.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)

	return dialog, wait
}
