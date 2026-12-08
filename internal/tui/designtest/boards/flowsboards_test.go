// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	designsettings "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Rows of the Sources board's add menu, from the top.
const (
	// menuJellyfin is the menu's Jellyfin row.
	menuJellyfin = iota
	// menuSubsonic is the menu's Navidrome / Subsonic row.
	menuSubsonic
	// menuPlex is the menu's Plex row.
	menuPlex
	// menuSoundCloud is the menu's SoundCloud row.
	menuSoundCloud
	// menuYouTube is the menu's YouTube row.
	menuYouTube
)

// flowBoards returns how the rig builds the flow boards, each a dialog over the Sources board:
//   - the Add Navidrome / Subsonic dialog, tested with a password or an API key.
//   - the Add Jellyfin dialog, showing its Quick Connect code with the focus on Cancel.
//   - the Link Plex dialog, whose link code expires in 14:32.
//   - the No keyring available dialog, which opens in the Add Jellyfin dialog's place while no
//     keyring answers.
//   - the Edit Navidrome dialog, of a server that signs in with a password or with an API key.
//   - the Import theme dialog over Settings › Appearance.
//   - the Welcome dialog of the first run.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func flowBoards(board string) (boardBuild, bool) {
	switch board {
	case "flow-add-navidrome-120x36":
		return addFlowBoard(menuSubsonic, nil, subsonicPassword), true
	case "flow-add-navidrome-120x36-api-key":
		return addFlowBoard(menuSubsonic, nil, subsonicAPIKey), true
	case "flow-jellyfin-quick-connect-120x36":
		return addFlowBoard(menuJellyfin, holdJellyfin, quickConnect), true
	case "flow-link-plex-120x36":
		return addFlowBoard(menuPlex, holdPlex, plexLinkLeft), true
	case "flow-keyring-unavailable-120x36":
		return addFlowBoard(menuJellyfin, noKeyring, nil), true
	case "flow-import-theme-120x36":
		return themeImportBoard, true
	case "first-run-120x36":
		return firstRunBoard, true
	case "flow-edit-navidrome-120x36":
		return editFlowBoard(nil), true
	case "flow-edit-navidrome-120x36-api-key":
		return editFlowBoard(apiKeyServer), true
	default:
		return nil, false
	}
}

// firstRunBoard builds the first run board, with the Welcome dialog of a gofi that has no music
// folders and no servers.
//
// The first run was not dismissed. The dialog counts 8,412 audio files in ~/Music, and gofi's theme
// follows the terminal, which is dark.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func firstRunBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	cfg := designConfig(t, designSources()[:1])
	cfg.Settings = map[string]string{settings.FirstRunKey: "true", settings.AppearanceKey: "auto"}
	cfg.Library = &library.MusicSetup{Found: source.FileCount{Missing: nil, Files: boardFiles}, Music: nil}

	r := openBoard(t, board, width, height, cfg)
	r.Send(tea.BackgroundColorMsg{Color: color.Black})

	return r
}

// themeImportBoard builds the theme import board, with the Import theme dialog over Settings ›
// Appearance.
//
// The dialog opens from Import…, with the board's file named and read. gofi is kept on auto in a
// dark terminal, and the theme cursor moved down to Catppuccin Mocha before the dialog opened.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func themeImportBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	cfg := designConfig(t, designSources())
	cfg.Settings = map[string]string{settings.AppearanceKey: "auto", settings.ThemeKey: "gofi"}
	cfg.Themes = &designsettings.ThemeFiles{Imported: designsettings.ThemeImport(t)}

	r := openBoard(t, board, width, height, cfg)
	countServer(r)
	r.Send(tea.BackgroundColorMsg{Color: color.Black})
	r.Press(keymap.Settings)
	r.Click(r.Cell("Appearance"))
	r.Press(keymap.Down, keymap.Down, keymap.Down)
	r.Click(r.Cell("Import…"))
	paste(r, designsettings.BoardThemeFile)
	r.Press(keymap.Enter)

	return r
}

// addFlowBoard returns the build of a board whose add dialog opens from the add menu's row over
// the Sources board and is filled in by fill.
//
// A board whose sign-in makes its calls wait changes the config through a function it passes. The
// commands that wait on a timer or on such a call are then left waiting once the Sources board
// shows.
//
// Parameters:
//   - row: the add menu's row.
//   - held: changes the config, or is nil to keep the design boards' own.
//   - fill: fills in the dialog, or is nil.
//
// Returns:
//   - boardBuild: the build.
func addFlowBoard(row int, held func(cfg *rig.Config), fill func(r *rig.Rig)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, sourcesLineup())
		if held != nil {
			held(cfg)
		}

		r := showSources(t, board, width, height, cfg)
		if held != nil {
			r.HoldTimers()
		}

		r.Press(keymap.New)
		r.Press(repeat(keymap.Down, row)...)
		r.Press(keymap.Enter)

		if fill != nil {
			fill(r)
		}

		return r
	}
}

// editFlowBoard returns the build of a board whose Edit dialog opens on Navidrome, the focused
// card of the Sources board.
//
// The accounts are the Sources board's, changed by change.
//
// Parameters:
//   - change: changes Navidrome's account, or is nil to keep it.
//
// Returns:
//   - boardBuild: the build.
func editFlowBoard(change func(acct *accounts.Account)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, sourcesLineup())

		for i := range cfg.Accounts.Listed {
			if cfg.Accounts.Listed[i].Key() == designtest.ServerKey && change != nil {
				change(&cfg.Accounts.Listed[i])
			}
		}

		r := showSources(t, board, width, height, cfg)
		r.Press(keymap.Edit)

		return r
	}
}

// apiKeyServer makes Navidrome's account sign in with an API key, which keeps no user.
//
// Parameters:
//   - acct: the account.
func apiKeyServer(acct *accounts.Account) {
	acct.User, acct.Fields = "", []string{signin.FieldAPIKey}
}

// subsonicPassword fills in the Add Navidrome / Subsonic dialog with the server's address, nick and
// the board's password, tests the sign-in and puts the focus back on the password.
//
// Parameters:
//   - r: the TUI, with the dialog open on the address.
func subsonicPassword(r *rig.Rig) {
	subsonicTested(r, "https://music.home.lan")
	r.Click(r.Cell("••••"))
}

// subsonicWith returns a fill of the Add Navidrome / Subsonic dialog with address, nick and the
// board's password.
//
// The fill tests the sign-in and moves the focus back from Test by back controls, two to the user
// or three to the address.
//
// Parameters:
//   - address: the server's address.
//   - back: how many controls the focus moves back.
//
// Returns:
//   - func(r *rig.Rig): the fill.
func subsonicWith(address string, back int) func(r *rig.Rig) {
	return func(r *rig.Rig) {
		subsonicTested(r, address)
		r.Press(repeat(keymap.PrevFocus, back)...)
	}
}

// subsonicTested types address, nick and the board's password into the Add Navidrome / Subsonic
// dialog and tests the sign-in with its Test button.
//
// Parameters:
//   - r: the TUI, with the dialog open on the address.
//   - address: the server's address.
func subsonicTested(r *rig.Rig, address string) {
	paste(r, address)
	r.Press(keymap.NextFocus)
	paste(r, "nick")
	r.Press(keymap.NextFocus)
	paste(r, designtest.BoardPassword)
	r.Click(r.Cell("Test    Use "))
}

// subsonicAPIKey fills in the Add Navidrome / Subsonic dialog with the server's address and an API
// key in place of a user and password, tests the sign-in and puts the focus back on the key.
//
// Parameters:
//   - r: the TUI, with the dialog open on the address.
func subsonicAPIKey(r *rig.Rig) {
	paste(r, "https://music.home.lan")
	r.Click(r.Cell("Use API key"))
	paste(r, strings.Repeat("k", boardKeyLength))
	r.Click(r.Cell("Test    Use "))
	r.Click(r.Cell("••••"))
}

// paste hands the TUI pasted text, as the terminal delivers a paste.
//
// Parameters:
//   - r: the TUI.
//   - text: the text.
func paste(r *rig.Rig, text string) {
	r.Send(tea.PasteMsg{Content: text})
}
