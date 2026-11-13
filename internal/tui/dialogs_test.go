// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// offscreenRows is how tall the canvas is that TestDialogGapsAreBlank draws a dialog on, taller
// than any dialog.
const offscreenRows = 200

// TestDialogArea covers where the dialogs show: over every row above the six rows of the full
// layout's Now playing panel, and inside the compact layout's main panel, below the header and
// the tab strip and within the panel's border.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, dialog.Area(120, 36))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, dialog.Area(80, 24))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 198, Height: 18}, dialog.Area(200, 27), "a compact layout's panel")
}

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

	return map[string]box.Drawer{
		"welcome": welcomeBoard(t), "welcome with two folders": twoFolders, "welcome on skip": onSkip,
		"subsonic": subsonicBoard(t), "subsonic with a warning": plain, "subsonic on the address": onURL,
		"station":       stationdialog.New(stationdialog.Deps{Adder: newFakeSetup(), Editor: nil, Remover: nil, Run: testRun(t)}),
		"quick connect": jellyfinBoard(t), "jellyfin password": password,
		"keyring": keyringBoard(), "keyring on continue": onContinue,
		"theme read": themeImportBoard(t), "theme unread": themeimportdialog.New(themeimportdialog.Deps{Keeper: &fakeThemeKeeper{}, Run: testRun(t)}, nil),
		"plex code": plexBoard(t), "plex servers": choosing, "plex many servers": many,
	}
}

// TestDialogGapsAreBlank covers every row a dialog names among its gaps holding nothing inside
// its border, in each of its states, so leaving the row out of a short area loses nothing.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	for name, shown := range gapDialogs(t) {
		off := canvas.New(120, offscreenRows, pal.Base)
		shown.Draw(off, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: offscreenRows}, pal)

		rect, ok := box.Box(off)
		require.True(t, ok, name)

		lister, listed := shown.(interface{ Gaps() []int })
		require.True(t, listed, name)

		rows := strings.Split(off.Plain(), "\n")

		for _, gap := range lister.Gaps() {
			require.Positive(t, gap, name)
			require.Less(t, gap, rect.Height-1, name)

			inside := string([]rune(rows[rect.Row+gap])[rect.Col+1 : rect.Col+rect.Width-1])
			assert.Equal(t, strings.Repeat(" ", rect.Width-style.BorderCells), inside, "%s row %d", name, gap)
		}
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
		vw := designView(t, "compact-albums")

		switch shown := dialogs[name].(type) {
		case *welcomedialog.Dialog:
			vw.welcome = shown
		case dialog.Dialog:
			vw.dialog = shown
		default:
			if name == "remove" {
				vw.tab, vw.sources = panelview.TabSources, boardSources(t).view
				vw.register(panelview.TabSources, vw.sources)
				_, _ = vw.sources.Key("x", "")

				break
			}

			vw.help.Open = true
		}

		rows := strings.Split(render(80, 24, &st, &vw, pal).Plain(), "\n")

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

// TestFittedDialogTakesClicks covers the clicks on a dialog fitted to the compact panel. Its
// controls take clicks where they show inside the panel once rows are left out. Skip closes the
// first run.
func TestFittedDialogTakesClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, true)
	rig.send(t, tea.WindowSizeMsg{Width: 80, Height: 24})
	rig.model.keepZones()

	w := welcomeOf(t, rig.model)
	require.NotNil(t, w)

	inside := dialog.Area(80, 24)

	for _, control := range []welcomedialog.Control{welcomedialog.Dark, welcomedialog.Skip, welcomedialog.Start} {
		_, row := rig.cellOfZone(t, w.ZoneOf(control))
		assert.True(t, row >= inside.Row && row < inside.Row+inside.Height, "%v at row %d", control, row)
	}

	rig.clickZone(t, w.ZoneOf(welcomedialog.Dark))
	assert.Equal(t, theme.ModeDark, rig.model.opts.Appearance)

	rig.model.keepZones()
	rig.clickZone(t, w.ZoneOf(welcomedialog.Skip))
	assert.Nil(t, rig.model.view.welcome, "Skip closed the first run")
}
