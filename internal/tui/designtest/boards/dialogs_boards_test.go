// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// welcomeStartCopy is the Welcome dialog's Start button, which its last rows show.
const welcomeStartCopy = "Start ▸"

// gapDialogs returns the dialogs that name their gaps, each in the states that draw different
// rows: the fields and buttons in focus, a warning under the address, details read, both modes
// of Add Jellyfin and both phases of Link Plex.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - map[string]box.Drawer: the dialogs by state.
func gapDialogs(t *testing.T) map[string]box.Drawer {
	t.Helper()

	twoFolders := welcomeBoard(t)
	twoFolders.Key(keymap.NextFocus, "")
	twoFolders.Key(keymap.Enter, "")
	twoFolders.Paste("/srv/music")
	twoFolders.Key(keymap.PrevFocus, "")
	twoFolders.Land(twoFolders.Count()())

	onSkip := welcomeBoard(t)
	onSkip.Key(keymap.PrevFocus, "")
	onSkip.Key(keymap.PrevFocus, "")

	plain := subsonicWith(t, "http://music.example.org", signin.FieldUser)
	onURL := subsonicWith(t, "https://music.home.lan", signin.FieldURL)

	password := jellyfinBoard(t)
	password.Key(keymap.Enter, "")

	onContinue := keyringOnContinue()

	choosing := plexChoices(t, "Den", "Attic")
	many := plexChoices(t, "1", "2", "3", "4", "5", "6")

	files := &rig.ThemeKeeper{}
	unread := themeimportdialog.New(themeimportdialog.Deps{Keeper: files, Read: files.ReadTheme, Run: testRun(t)}, nil)

	return map[string]box.Drawer{
		"welcome": welcomeBoard(t), "welcome with two folders": twoFolders, "welcome on skip": onSkip,
		"subsonic": subsonicBoard(t), "subsonic with a warning": plain, "subsonic on the address": onURL,
		"station":       stationdialog.New(stationdialog.Deps{Adder: newFakeSetup(), Editor: nil, Remover: nil, Run: testRun(t)}),
		"quick connect": jellyfinBoard(t), "jellyfin password": password,
		"keyring": keyringBoard(), "keyring on continue": onContinue,
		"theme read": themeImportBoard(t), "theme unread": unread,
		"plex code": plexBoard(t), "plex servers": choosing, "plex many servers": many,
	}
}

// TestDialogsKeepToTheCompactPanel covers every dialog, the remove dialog of the Sources view and
// the help overlay at 80x24. Each shows inside the main panel, so the header, the tab strip and the
// panel's corners stay as they are. Its own border stays whole, and its buttons, or the help's
// footer, still show.
func TestDialogsKeepToTheCompactPanel(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.State()

	// buttons names a text each dialog shows on its last rows.
	buttons := map[string]string{
		"welcome": welcomeStartCopy, "welcome with two folders": welcomeStartCopy, "welcome on skip": welcomeStartCopy,
		"subsonic": "Add source", "subsonic with a warning": "Add source", "subsonic on the address": "Add source",
		"station": "Add station", "quick connect": "Use password", "jellyfin password": "Quick Connect",
		"keyring": box.ContinueCopy, "keyring on continue": box.ContinueCopy,
		"theme read": "Import & apply", "theme unread": "Import & apply",
		"plex code": signindialog.CopyLinkCopy, "plex servers": caption.AddSourceLabel, "plex many servers": caption.AddSourceLabel,
		"help": "esc close", "remove": " " + box.RemoveCopy + " ",
	}

	dialogs := gapDialogs(t)

	for name, want := range buttons {
		vw := designBoard(t, "compact-albums")

		switch shown := dialogs[name].(type) {
		case *welcomedialog.Dialog:
			showDialog(&vw, shown)
		case dialog.Dialog:
			showDialog(&vw, shown)
		default:
			if name == "remove" {
				vw.tab, vw.views.Sources = panelview.TabSources, boardSources(t).view
				_, _ = vw.views.Sources.Key("x", "")

				break
			}

			vw.help.Open = true
		}

		shown := registered(t, vw)
		rows := strings.Split(render(80, 24, &st, &shown, pal).Plain(), "\n")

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
