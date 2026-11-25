// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/listenbrainz"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The settings boards the setup names.
const (
	// boardAPIKey is a Last.fm API key as long as the one the link board masks.
	boardAPIKey = "0123456789abcdef0123456789abcdef"
	// boardSignInAgain is the Scrobbling board of a ListenBrainz link that refused the sign-in,
	// with its warning toast.
	boardSignInAgain = "settings-scrobbling-120x36-sign-in-again"
)

// settingsSectionBoard sets up the TUI state of the settings section boards and the Scrobbling link
// boards. The Settings view shows the board's section over the Navidrome player of the Appearance
// board. Its controls are in focus with the cursor on the board's row.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func settingsSectionBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	if !strings.HasPrefix(board, "settings-") || strings.HasPrefix(board, "settings-appearance-120x36") {
		return false
	}

	vw.settings, vw.views.Sources = settingsBoardState(t, board)
	showDialog(vw, settingsBoardDialog(t, board))

	if board == boardSignInAgain {
		// The board's toast is the one a report of ListenBrainz refusing the sign-in pushes.
		reports := scrobble.NewReports()
		vw.toasts.Scrobbled(&reports, &scrobble.Report{Stream: "", Entry: 0, Services: []scrobble.ServiceReport{{
			Service: scrobble.ListenBrainz, Queued: 0, Play: scrobble.PlaySent, Linked: true, On: true, Failing: false,
			Refused: true,
		}}})
	}

	return true
}

// settingsBoardState returns the Settings view a settings section board shows, through the calls
// and clicks that lead there. The board's settings, links and desktop check are read. The board's
// section is open with the cursor on the board's row. It also returns the Sources view the Settings
// view reads.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - *settingsview.State: the view.
//   - *sourcesview.State: the Sources view it reads.
func settingsBoardState(t *testing.T, board string) (*settingsview.State, *sourcesview.State) {
	t.Helper()

	sections := map[string]struct {
		section settingsview.Section
		stop    int
	}{
		"playback": {settingsview.SectionPlayback, 1}, "library": {settingsview.SectionLibrary, 2},
		"sources": {settingsview.SectionSources, 4}, "scrobbling": {settingsview.SectionScrobbling, 2},
		"desktop": {settingsview.SectionDesktop, 0}, "advanced": {settingsview.SectionAdvanced, 0},
	}

	name := strings.TrimPrefix(strings.SplitN(board, "-120x36", 2)[0], "settings-")
	at, ok := sections[name]
	require.True(t, ok, "board %s", board)

	links := settings.BoardLinks()

	switch board {
	case "settings-scrobbling-120x36-link-listenbrainz":
		links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
		at.stop = 0
	case boardSignInAgain:
		links[0].Queued, links[0].Refused = 3, true
	default:
	}

	sources := boardSettingsSources(t)
	report := scrobble.NewReports()
	state := settingsview.New(&panelview.Runtime{Ctx: t.Context(), Run: testRun(t)}, &settingsview.Deps{
		Store: nil, Lister: &settings.Lister{Err: nil, Values: settings.Values()},
		Links: &settings.ScrobbleLinks{Err: nil, Statuses: links}, Sources: sources, Scrobble: &report,
		Probe: settings.BoardProbe, Terminals: settings.BoardTerminals{}, Platform: boardPlatform(board),
		Exporter: nil, KeepPick: nil, ServiceName: scrobble.LabelOf,
		Apply: func(string, string) {}, Dirs: settings.BoardDirs(), LogLevel: settings.BoardLogLevel,
		Output: settings.BoardOutput(), Kept: theme.Pick{Name: "gofi", Mode: theme.ModeAuto},
		Themes: settings.Themes(t), Detected: theme.Dark,
	})
	state.Resize(settings.Panel())

	for _, cmd := range []tea.Cmd{
		state.Open(), state.OpenSection(settingsview.SectionScrobbling),
		state.OpenSection(settingsview.SectionDesktop), state.OpenSection(at.section),
	} {
		for _, msg := range designtest.RunCmds(cmd) {
			_, landed := state.Update(msg)
			require.True(t, landed, "%T", msg)
		}
	}

	_, ok = state.Click(pane.LineZone{Stop: at.stop})
	require.True(t, ok)

	terminalBoard(t, state, board)
	rateBoard(t, state, board)

	return state, sources
}

// boardPlatform returns what the system of a settings board supports. macOS opens the TUI of gofi
// serve but has no desktop integrations. Windows has neither. Every other board is Linux's, with
// both.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - platform.Features: the system's features.
func boardPlatform(board string) platform.Features {
	switch {
	case strings.HasSuffix(board, "-macos"):
		return platform.Features{Integrations: false, Attach: true}
	case strings.HasSuffix(board, "-windows"):
		return platform.Features{Integrations: false, Attach: false}
	default:
		return platform.Features{Integrations: true, Attach: true}
	}
}

// terminalBoard drives the Terminal picker as its boards show it: its menu open with the cursor
// on kitty, or a custom command typed into its field.
//
// Parameters:
//   - t: the test.
//   - state: the Settings view on the Desktop section.
//   - board: the board's name.
func terminalBoard(t *testing.T, state *settingsview.State, board string) {
	t.Helper()

	// terminalStop is the Terminal row's place among the Desktop section's lines.
	const terminalStop = 5

	keys := map[string][]string{
		"settings-desktop-120x36-terminal-menu": {keymap.Down, keymap.Down, keymap.Down},
		"settings-desktop-120x36-terminal-custom": {
			keymap.Down, keymap.Down, keymap.Down, keymap.Down, keymap.Down, keymap.Down, keymap.Enter,
		},
	}[board]
	if keys == nil {
		return
	}

	_, ok := state.Click(pane.LineZone{Stop: terminalStop})
	require.True(t, ok)

	_, ok = state.Key(keymap.Enter, "")
	require.True(t, ok)

	for _, key := range keys {
		_, ok = state.Key(key, "")
		require.True(t, ok, key)
	}

	if board == "settings-desktop-120x36-terminal-custom" {
		_, pasted := state.Update(tea.PasteMsg{Content: "foot --app-id gofi"})
		require.True(t, pasted)
	}
}

// rateBoard drives the Sample rate picker as its board shows it: a click opens its menu, and the
// cursor moves to 96 kHz.
//
// Parameters:
//   - t: the test.
//   - state: the Settings view on the Playback section.
//   - board: the board's name.
func rateBoard(t *testing.T, state *settingsview.State, board string) {
	t.Helper()

	if board != "settings-playback-120x36-rate-menu" {
		return
	}

	_, ok := state.Click(pane.PickerZone{Stop: 0})
	require.True(t, ok)

	for range 4 {
		_, ok = state.Key(keymap.Down, "")
		require.True(t, ok)
	}
}

// boardSettingsSources returns the Sources view the settings section boards read: the sources
// of the Sources board with Jellyfin not checked yet, and the music folders kept current as the
// Library board says.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesview.State: the Sources view.
func boardSettingsSources(t *testing.T) *sourcesview.State {
	t.Helper()

	lineup := boardLineup(&accounts.TestedServer{Err: nil, Tests: 0})
	lineup[1].Status = source.StatusUnchecked

	sources := testSources(t, lineup)
	sources.Watch(&source.WatchStatus{
		Folders: []source.WatchedFolder{
			{Root: filepath.Join(xdg.Home, "Music"), State: source.FolderWatched},
			{Root: settings.BoardNASFolder, State: source.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	})

	return sources
}

// boardSettings returns the Settings view the Settings › Appearance board shows. It lists the
// board's themes with gofi kept on auto, fitted to the board's main panel. The cursor is moved to
// Catppuccin Mocha.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settingsview.State: the view.
func boardSettings(t *testing.T) *settingsview.State {
	t.Helper()

	state := settingsview.New(&panelview.Runtime{Ctx: t.Context(), Run: testRun(t)}, &settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: nil, Scrobble: nil, Probe: nil, Exporter: nil, KeepPick: nil,
		ServiceName: scrobble.LabelOf, Apply: func(string, string) {}, Dirs: settings.BoardDirs(),
		LogLevel: settings.BoardLogLevel, Output: settings.BoardOutput(),
		Kept: theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, Themes: settings.Themes(t), Detected: theme.Dark,
	})
	state.Resize(settings.Panel())

	for range 3 {
		state.Key(keymap.Down, "")
	}

	return state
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
		dialog.Paste(settings.BoardToken)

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

// lastfmBoard returns the Link Last.fm dialog as the board of its wait shows it, through the keys a
// user would give it. The API account is typed and the sign-in started, which waits for the user to
// allow gofi.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *lastfmdialog.Dialog: the dialog.
//   - tea.Cmd: the wait, which links the board's account.
func lastfmBoard(t *testing.T) (*lastfmdialog.Dialog, tea.Cmd) {
	t.Helper()

	dialog := lastfmdialog.New(lastfmdialog.Deps{Parent: t.Context(), Linker: settings.NewLastfm(), Run: testRun(t)})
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
