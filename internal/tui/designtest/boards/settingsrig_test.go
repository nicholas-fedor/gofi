// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/adrg/xdg"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	designsettings "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// The settings boards the builds name.
const (
	// boardSavedFile is the file the theme editor saves the copy of gofi Dark to, in the themes
	// directory.
	boardSavedFile = "gofi-dark-copy.toml"
	// boardThemeCursor is the row of Catppuccin Mocha, where the Appearance board's cursor rests.
	boardThemeCursor = 3
	// boardAPIKey is a Last.fm API key as long as the one the link board masks.
	boardAPIKey = "0123456789abcdef0123456789abcdef"
	// boardSaveFailed is the Appearance board of a theme editor save that failed, with its error
	// toast over the editor.
	boardSaveFailed = "settings-appearance-120x36-theme-save-failed"
	// boardSignInAgain is the Scrobbling board of a ListenBrainz link that refused the sign-in,
	// with its warning toast.
	boardSignInAgain = "settings-scrobbling-120x36-sign-in-again"
	// boardEqualizer is the Playback board of the Equalizer dialog on Bass boost.
	boardEqualizer = "settings-playback-120x36-equalizer"
	// equalizerStop is the Equalizer row's place among the Playback section's lines.
	equalizerStop = 5
	// appearanceRow is the Appearance section's row in the section list, where the Settings view
	// opens.
	appearanceRow = 2
	// desktopRow is the Desktop section's row in the section list.
	desktopRow = 5
	// terminalStop is the Terminal row's place among the Desktop section's lines.
	terminalStop = 5
	// articlesMoves is how many rows the cursor moves from the Library board's folder row to the
	// Sort without row.
	articlesMoves = 4
)

// errBoardDiskFull is why the failed save board's save fails.
var errBoardDiskFull = cause.Mark(errors.New("no space left on device"), cause.DiskFull)

// settingsSection is where a settings section board's cursor rests.
//
// It has the section's row in the section list and the row of its controls the cursor is on.
type settingsSection struct {
	// row is the section's row in the section list, from the top.
	row int
	// stop is the row of the section's controls the cursor is on.
	stop int
}

// themeContextBoard builds the Appearance board with a right click on gofi Dark, the theme in use,
// which moves the cursor there and opens the theme's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func themeContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := appearanceBoard(t, board, width, height)
	r.RightClick(themeContextCol, themeContextRow)

	return r
}

// settingsBoards returns how the rig builds the settings section boards, the Scrobbling link
// boards, the Appearance board, and the theme editor boards:
//   - the Appearance board lists the first nine themes with the cursor on Catppuccin Mocha, and its
//     context menu board right clicks gofi Dark, the theme in use.
//   - each section board opens its section with the cursor on the board's row. The Terminal and
//     Sample rate boards open their picker.
//   - each link board opens the Link dialog of its service from the Scrobbling section and types
//     its account, and the Last.fm boards start the sign-in.
//   - the boards of the theme editor edit a copy of gofi Dark with its accent typed over. The
//     discard board asks to discard the changes. The saved theme board saves the copy, and the
//     failed save board fails to.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func settingsBoards(board string) (boardBuild, bool) {
	switch board {
	case "settings-appearance-120x36":
		return appearanceBoard, true
	case "settings-appearance-120x36-context-menu":
		return themeContextBoard, true
	case "settings-appearance-120x36-theme-saved", boardSaveFailed:
		return savedThemeBoard, true
	case "settings-appearance-120x36-new-theme":
		return themeEditorBoard(designsettings.BoardAccent), true
	case "settings-appearance-120x36-theme-contrast":
		return themeEditorBoard(designsettings.BoardHardAccent), true
	case "settings-appearance-120x36-theme-discard":
		return themeEditorBoard(designsettings.BoardAccent, keymap.Esc), true
	default:
	}

	sections := map[string]settingsSection{
		"playback": {row: 0, stop: 1}, "library": {row: 1, stop: 2}, "sources": {row: 3, stop: 4},
		"scrobbling": {row: 4, stop: 2}, "desktop": {row: desktopRow, stop: 0}, "advanced": {row: 6, stop: 0},
		"log": {row: 7, stop: 0},
	}

	name, settingsBoard := strings.CutPrefix(strings.SplitN(board, "-120x36", 2)[0], "settings-")

	at, ok := sections[name]
	if !settingsBoard || !ok {
		return nil, false
	}

	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		links := designsettings.BoardLinks()

		switch board {
		case "settings-scrobbling-120x36-link-listenbrainz":
			links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
			at.stop = 0
		case boardSignInAgain:
			links[0].Queued, links[0].Refused = 3, true
		case boardEqualizer:
			at.stop = equalizerStop
		default:
		}

		r := openSettings(t, board, width, height, links)
		openSection(r, at)
		settingsBoardKeys(r, board)

		return r
	}, true
}

// openSettings builds the TUI of a settings board and opens the Settings view over the Navidrome
// player, on the Appearance section.
//
// The TUI lists the built-in themes, and its theme editor saves to the themes directory. The failed
// save board's saves fail as they do on a full disk. It reads the board's settings, links, desktop
// check, terminals, directories, log level, and audio output.
//
// The sources are the Sources board's, with Jellyfin not checked yet. Only Navidrome was listed,
// and the sidebar counts its albums. The music folders are kept current as the Library board says.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//   - links: how the scrobbling services are linked.
//
// Returns:
//   - *rig.Rig: the TUI.
func openSettings(t *testing.T, board string, width, height int, links []scrobble.Status) *rig.Rig {
	t.Helper()

	dirs := designsettings.BoardDirs()
	log := zerolog.New(io.Discard).Level(zerolog.InfoLevel)
	music := filepath.Join(xdg.Home, "Music")

	srcs := sourcesLineup()
	srcs[1].Status = source.StatusUnchecked

	cfg := designConfig(t, srcs)
	cfg.Dirs, cfg.Log, cfg.Platform = &dirs, &log, boardPlatform(board)
	cfg.Terminals, cfg.Desktop = &designsettings.BoardTerminals{}, designsettings.BoardProbe
	cfg.Recent = designsettings.BoardLog{}
	keeper := &designsettings.ThemeFiles{}
	keeper.SavePath = filepath.Join(dirs.Themes(), boardSavedFile)

	if board == boardSaveFailed {
		keeper.SaveErr = errBoardDiskFull
	}

	cfg.Scrobble, cfg.Themes = designsettings.NewScrobbler(links), keeper

	r := openBoard(t, board, width, height, cfg)

	// The Advanced board shows Motion on, as by default. The rig's toasts still show at once, since
	// only the settings' change signal hands the stored value to the clock.
	_, err := r.Session.Settings.SetAll(t.Context(), map[string][]string{
		"audio.replaygain": {"album"}, "audio.replaygain_fallback": {"-6"},
		settings.LocalPathsKey: {music, designsettings.BoardNASFolder}, settings.MotionKey: {"true"},
	})
	require.NoError(t, err)

	countServer(r)
	r.Send(ask.WatchMsg{Status: source.WatchStatus{
		Folders: []source.WatchedFolder{
			{Root: music, State: source.FolderWatched},
			{Root: designsettings.BoardNASFolder, State: source.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	}})

	st := designtest.ServerState()
	st.Output = designsettings.BoardOutput()
	r.Send(live.StateMsg(st))
	r.Press(keymap.Settings)

	return r
}

// openSection opens the board's section and moves its cursor to the board's row.
//
// It first gives the section list the focus and moves its cursor to the board's section, through
// the Scrobbling and Desktop sections, which read the links and check the desktop as they show.
//
// Parameters:
//   - r: the TUI, with the Settings view open on the Appearance section.
//   - at: the board's section and row.
func openSection(r *rig.Rig, at settingsSection) {
	// Esc hands the section list the focus from the Appearance section's theme list.
	r.Press(keymap.Esc)
	r.Press(repeat(keymap.Down, desktopRow-appearanceRow)...)

	if at.row < desktopRow {
		r.Press(repeat(keymap.Up, desktopRow-at.row)...)
	} else {
		r.Press(repeat(keymap.Down, at.row-desktopRow)...)
	}

	r.Press(keymap.Enter)
	r.Press(repeat(keymap.Down, at.stop)...)
}

// settingsBoardKeys gives a settings board's section the keys its board shows the outcome of:
//   - the Terminal boards open the Terminal picker, on which the menu board moves its cursor to
//     kitty. The custom board types a command into the custom field.
//   - the Sample rate board opens its picker and moves the cursor to 96 kHz.
//   - the Sort without boards open its picker, where the custom board chooses Custom words and
//     edits the chosen words in the row's field.
//   - the link boards open their Link dialog and type the account. The Last.fm boards start the
//     sign-in, and the board of the wait for approval starts that wait without running it.
//   - the Equalizer board opens the dialog from the Equalizer row, picks Bass boost, and puts the
//     focus on the 63 Hz slider. The Settings view then hears of the change of the settings.
//   - the sign-in again board hears the scrobbler's report of ListenBrainz refusing the sign-in
//     with three plays queued, whose toast stays up.
//
// Parameters:
//   - r: the TUI, with the board's section open.
//   - board: the board's name.
func settingsBoardKeys(r *rig.Rig, board string) {
	switch board {
	case "settings-desktop-120x36-terminal-menu":
		r.Press(repeat(keymap.Down, terminalStop)...)
		r.Press(keymap.Enter, keymap.Down, keymap.Down, keymap.Down)
	case "settings-desktop-120x36-terminal-custom":
		r.Press(repeat(keymap.Down, terminalStop)...)
		r.Press(keymap.Enter)
		r.Press(repeat(keymap.Down, 6)...)
		r.Press(keymap.Enter)
		paste(r, "foot --app-id gofi")
	case "settings-library-120x36-articles-menu":
		r.Press(repeat(keymap.Down, articlesMoves)...)
		r.Press(keymap.Enter)
	case "settings-library-120x36-articles-custom":
		r.Press(repeat(keymap.Down, articlesMoves)...)
		r.Press(keymap.Enter, keymap.Down, keymap.Down, keymap.Enter)
	case "settings-playback-120x36-rate-menu":
		r.Press(keymap.Up, keymap.Enter)
		r.Press(repeat(keymap.Down, 4)...)
	case "settings-scrobbling-120x36-link-listenbrainz":
		r.Press(keymap.Enter)
		paste(r, designsettings.BoardToken)
	case "settings-scrobbling-120x36-link-lastfm":
		lastfmAccount(r)
	case "settings-scrobbling-120x36-lastfm-authorize":
		lastfmAccount(r)
		r.Update(r.Pressed(keymap.Enter))
	case "settings-scrobbling-120x36-lastfm-linked":
		lastfmAccount(r)
		r.Press(keymap.Enter)
	case boardEqualizer:
		// The dialog opens with the focus on the sliders. The stepper of the preset picks Bass boost,
		// and the focus goes back to the sliders and on to 63 Hz.
		r.Press(keymap.Enter, keymap.PrevFocus, keymap.PrevFocus, keymap.Right, keymap.NextFocus, keymap.NextFocus)
		r.Press(keymap.Right, keymap.Right)
		// The running gofi tells the TUI of each change of the settings, which the Settings view
		// reads again.
		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeAuto}})
	case boardSignInAgain:
		r.HoldTimers()
		r.Send(live.ScrobbleMsg(scrobble.Report{Stream: "", Entry: 0, Services: []scrobble.ServiceReport{{
			Service: scrobble.ListenBrainz, Queued: 3, Play: scrobble.PlaySent, Linked: true, On: true, Failing: false,
			Refused: true,
		}}}))
	default:
	}
}

// lastfmAccount opens the Link Last.fm dialog from the Last.fm row and types the API account.
//
// Parameters:
//   - r: the TUI, with the cursor on the Scrobbling section's Last.fm row.
func lastfmAccount(r *rig.Rig) {
	r.Press(keymap.Enter)
	paste(r, boardAPIKey)
	r.Press(keymap.NextFocus)
	paste(r, boardAPIKey)
}

// themeEditorBoard returns the build of a theme editor board over the Appearance section.
//
// New theme… opens the editor on a copy of gofi Dark. The cursor goes down to the accent, and enter
// edits it. Then accent is typed over its color, and the keys are pressed.
//
// Parameters:
//   - accent: the color typed.
//   - keys: the keys, such as esc to ask to discard the changes.
//
// Returns:
//   - boardBuild: the build.
func themeEditorBoard(accent string, keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := openSettings(t, board, width, height, designsettings.BoardLinks())
		r.Click(r.Cell("New theme…"))
		r.Press(repeat(keymap.Down, designsettings.BoardAccentRow)...)
		r.Press(keymap.Enter, keymap.ClearLine)
		paste(r, accent)
		r.Press(keys...)

		return r
	}
}

// boardPlatform returns what the system of a settings board supports.
//
// macOS opens the TUI of gofi serve but has no desktop integrations, and Windows has neither. Every
// other board is Linux's, with both.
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

// appearanceBoard builds the Appearance board, with the Settings view open on the Appearance
// section and the cursor moved down the theme list to Catppuccin Mocha.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func appearanceBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := openSettings(t, board, width, height, designsettings.BoardLinks())
	r.Press(repeat(keymap.Down, boardThemeCursor)...)

	return r
}

// savedThemeBoard builds the saved theme board and the failed save board, where ctrl+s saves the
// theme editor's copy of gofi Dark with its accent typed over.
//
// The rig leaves the toasts' timeouts waiting. The saved theme board shows the toast that says
// which file was saved. The failed save board shows its error toast over the editor, which is still
// open.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func savedThemeBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := themeEditorBoard(designsettings.BoardAccent)(t, board, width, height)
	r.HoldTimers()
	r.Press(keymap.Save)

	return r
}
