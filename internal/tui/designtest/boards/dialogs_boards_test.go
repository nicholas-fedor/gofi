// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// welcomeStartCopy is the Welcome dialog's button that starts gofi.
const welcomeStartCopy = "Start ▸"

// gapDialogs returns how the rig shows each dialog that the test of the compact layout draws, each
// over the 80x24 Albums board or the Sources board:
//   - the Welcome dialog, with a second folder added and counted, or on its skip.
//   - the Add Navidrome / Subsonic dialog after its test, with the focus on its password or its
//     address, or on its user with a warning for an address without TLS.
//   - the Add station dialog.
//   - the Add Jellyfin dialog, showing its Quick Connect code or its password.
//   - the No keyring available dialog, on its file or on its continue.
//   - the Import theme dialog, with a file read or before one is read.
//   - the Link Plex dialog, showing its code or the servers to choose from, two or six.
//   - the help overlay and the remove dialog.
//
// Returns:
//   - map[string]boardBuild: the builds, by the dialog's name in the test.
func gapDialogs() map[string]boardBuild {
	welcome := func(keys ...string) boardBuild {
		return func(t *testing.T, board string, width, height int) *rig.Rig {
			t.Helper()

			r := firstRunBoard(t, board, width, height)
			r.Press(keys...)

			return r
		}
	}

	return map[string]boardBuild{
		"welcome": welcome(),
		"welcome with two folders": func(t *testing.T, board string, width, height int) *rig.Rig {
			t.Helper()

			r := welcome(keymap.NextFocus, keymap.Enter)(t, board, width, height)
			paste(r, "/srv/music")
			r.Press(keymap.PrevFocus)

			return r
		},
		"welcome on skip":         welcome(keymap.PrevFocus, keymap.PrevFocus),
		"subsonic":                addFlowBoard(menuSubsonic, nil, subsonicPassword),
		"subsonic with a warning": addFlowBoard(menuSubsonic, nil, subsonicWith("http://music.example.org", 2)),
		"subsonic on the address": addFlowBoard(menuSubsonic, nil, subsonicWith("https://music.home.lan", 3)),
		"station":                 pressedBoard(panelview.TabRadio.Key(), keymap.New),
		"quick connect":           addFlowBoard(menuJellyfin, holdJellyfin, quickConnect),
		"jellyfin password": addFlowBoard(menuJellyfin, holdJellyfin, func(r *rig.Rig) {
			quickConnect(r)
			r.Press(keymap.Enter)
		}),
		"keyring":             addFlowBoard(menuJellyfin, noKeyring, nil),
		"keyring on continue": addFlowBoard(menuJellyfin, noKeyring, func(r *rig.Rig) { r.Press(keymap.PrevFocus) }),
		"theme read":          themeImportDialog(true),
		"theme unread":        themeImportDialog(false),
		"plex code":           addFlowBoard(menuPlex, holdPlex, nil),
		"plex servers":        addFlowBoard(menuPlex, plexServers("Den", "Attic"), nil),
		"plex many servers":   addFlowBoard(menuPlex, plexServers("1", "2", "3", "4", "5", "6"), nil),
		"help":                pressedBoard(keymap.Help),
		"remove":              sourcesTabBoard(keymap.Remove),
	}
}

// TestDialogsKeepToTheCompactPanel covers each dialog in the compact layout keeping to the main
// panel's rows.
//
// Each dialog leaves the header and the tab strip alone, and its box spans the panel's rows whole,
// with its buttons inside.
func TestDialogsKeepToTheCompactPanel(t *testing.T) {
	t.Parallel()

	buttons := map[string]string{
		"welcome": welcomeStartCopy, "welcome with two folders": welcomeStartCopy, "welcome on skip": welcomeStartCopy,
		"subsonic": "Add source", "subsonic with a warning": "Add source", "subsonic on the address": "Add source",
		"station": "Add station", "quick connect": "Use password", "jellyfin password": "Quick Connect",
		"keyring": box.ContinueCopy, "keyring on continue": box.ContinueCopy,
		"theme read": "Import & apply", "theme unread": "Import & apply",
		"plex code": signindialog.CopyLinkCopy, "plex servers": caption.AddSourceLabel, "plex many servers": caption.AddSourceLabel,
		"help": "esc close", "remove": " " + box.RemoveCopy + " ",
	}

	dialogs := gapDialogs()

	for name, want := range buttons {
		var rows []string

		synctest.Test(t, func(t *testing.T) {
			build, ok := dialogs[name]
			if !assert.True(t, ok, name) {
				return
			}

			rows = strings.Split(build(t, "compact-albums-80x24", 80, 24).Screen().Frame().Plain(), "\n")
		})

		if !assert.Len(t, rows, 24, name) {
			continue
		}

		assert.False(t, strings.ContainsAny(rows[0]+rows[1], "╭╮╰╯│"), "%s: the header and the tab strip", name)
		assert.True(t, strings.HasPrefix(rows[2], "╭─ "), "%s: %s", name, rows[2])
		assert.True(t, strings.HasSuffix(rows[2], "╮"), "%s: %s", name, rows[2])
		assert.True(t, strings.HasPrefix(rows[18], "╰─"), "%s: %s", name, rows[18])
		assert.True(t, strings.HasSuffix(rows[18], "─╯"), "%s: %s", name, rows[18])

		inside := strings.Join(rows[3:18], "\n")
		assert.Contains(t, inside, want, name)
		assert.Equal(t, strings.Count(inside, "╭"), strings.Count(inside, "╰"), "%s: the box is whole", name)
	}
}

// pressedBoard returns the build of the 80x24 Albums board over the design sources, after which
// the keys are pressed.
//
// Parameters:
//   - keys: the keys, such as ? to open the help overlay.
//
// Returns:
//   - boardBuild: the build.
func pressedBoard(keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := shownBoard(t, board, width, height)
		r.Press(keys...)

		return r
	}
}

// themeImportDialog returns the build of the Import theme dialog over the Settings view's
// Appearance section, opened from its Import… button.
//
// A dialog that reads a file takes the path of the board's file and reads it.
//
// Parameters:
//   - read: whether the dialog reads a file.
//
// Returns:
//   - boardBuild: the build.
func themeImportDialog(read bool) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, designSources())
		cfg.Themes = &settings.ThemeFiles{Imported: settings.ThemeImport(t)}

		r := openBoard(t, board, width, height, cfg)
		r.Press(keymap.Settings)
		r.Click(r.Cell("Appearance"))
		r.Click(r.Cell("Import…"))

		if read {
			paste(r, settings.BoardThemeFile)
			r.Press(keymap.Enter)
		}

		return r
	}
}
