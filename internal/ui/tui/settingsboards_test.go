// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Sample data of the settings section boards.
const (
	// boardNASFolder is the music folder on a network share the Library board lists.
	boardNASFolder = "/mnt/nas/music"
	// boardDesktop is what the desktop check reports on the Notifications board.
	boardDesktop = "session bus, notifications by dunst 1.12.2"
	// boardUser is the account the Scrobbling boards link.
	boardUser = "nick"
	// boardToken is a ListenBrainz user token as long as the one the link board masks.
	boardToken = "0123456789abcdef0123456789abcdef0123"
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
		{Service: scrobble.ListenBrainz, User: boardUser, Queued: 0, Linked: true},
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

	lineup := boardLineup(&testedServer{err: nil, tests: 0})
	lineup[1].Status = StatusUnchecked

	sources := testSources(t, lineup)
	sources.local = localActivity{
		folders: []watch.Folder{
			{Root: filepath.Join(xdg.Home, "Music"), State: watch.FolderWatched},
			{Root: boardNASFolder, State: watch.FolderPolled},
		},
		percent: 0, poll: 15, scanning: false, watching: false, missing: false,
	}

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
		dialog := newListenBrainzDialog(nil, testRun(t))
		dialog.Paste(boardToken)

		return dialog
	case "settings-scrobbling-120x36-link-lastfm":
		dialog := newLastfmDialog(t.Context(), nil, testRun(t))
		dialog.Paste(boardAPIKey)
		dialog.Key(keymap.NextFocus, "")
		dialog.Paste(boardAPIKey)

		return dialog
	case "settings-scrobbling-120x36-lastfm-authorize":
		dialog := newLastfmDialog(t.Context(), nil, testRun(t))
		dialog.phase, dialog.status = lastfmWaiting, form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}
		dialog.focus = form.Focus{At: lastfmCopyControl, Count: lastfmWaitControls}

		return dialog
	case "settings-scrobbling-120x36-lastfm-linked":
		dialog := newLastfmDialog(t.Context(), nil, testRun(t))
		dialog.linked(&lastfmLinkedMsg{err: nil, owner: dialog, user: boardUser, gen: 0})

		return dialog
	default:
		return nil
	}
}
