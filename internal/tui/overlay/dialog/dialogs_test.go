// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
)

// What the dialog tests draw and find on the frame.
const (
	// offscreenRows is how tall the canvas is that TestDialogGapsAreBlank draws a dialog on,
	// taller than any dialog.
	offscreenRows = 200
	// welcomeStartCopy is the Welcome dialog's Start button, which its last rows show.
	welcomeStartCopy = "Start ▸"
	// appearanceRow is the Welcome dialog's choice of appearance.
	appearanceRow = "Auto   Dark   Light"
	// darkCol is how many cells into the appearance row Dark starts.
	darkCol = 7
	// lightCol is how many cells into the appearance row Light starts.
	lightCol = 14
)

// TestDialogArea covers where the dialogs show in the full and compact layouts.
//
// In the full layout they cover every row above the six rows of the Now playing panel. In the
// compact layout they show inside the main panel's border, below the header and the tab strip.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, dialog.Area(120, 36))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, dialog.Area(80, 24))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 198, Height: 18}, dialog.Area(200, 27), "a compact layout's panel")
}

// gapDialogs returns the dialogs that name their gaps, each in the states that draw different rows.
//
// The states cover these:
//   - the fields and buttons in focus.
//   - a warning under the address.
//   - details read.
//   - both modes of Add Jellyfin.
//   - both phases of Link Plex.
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

	unreadKeeper := &rig.ThemeKeeper{}
	unread := themeimportdialog.New(themeimportdialog.Deps{
		Keeper: unreadKeeper, Read: unreadKeeper.ReadTheme, Run: designtest.Run(t),
	}, nil)

	return map[string]box.Drawer{
		"welcome": welcomeBoard(t), "welcome with two folders": twoFolders, "welcome on skip": onSkip,
		"subsonic":                subsonicWith(t, "https://music.home.lan", signin.FieldPassword),
		"subsonic with a warning": plain, "subsonic on the address": onURL,
		"station":       addStation(t),
		"quick connect": jellyfinBoard(t), "jellyfin password": password,
		"keyring": keyringBoard(), "keyring on continue": onContinue,
		"theme read": themeImportBoard(t), "theme unread": unread,
		"plex code": plexBoard(t), "plex servers": choosing, "plex many servers": many,
	}
}

// addStation returns the Add station dialog, as its spec opens it for the Radio view's ask.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - box.Drawer: the dialog.
func addStation(t *testing.T) box.Drawer {
	t.Helper()

	opened, _, ok := stationdialog.Spec(radiotest.NewStations()).Open(
		&dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}, ask.AddStationMsg{},
	)
	require.True(t, ok)

	return opened
}

// welcomeBoard returns the Welcome dialog the first run board shows:
//   - ~/Music counted at 8,412 audio files.
//   - gofi's theme following the terminal, which is dark.
//   - the folder in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *welcomedialog.Dialog: the dialog.
func welcomeBoard(t *testing.T) *welcomedialog.Dialog {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	w := welcomedialog.New(&dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, &welcomedialog.Deps{
		Setup: newSetup(t), Settings: nil, Apply: func(string, string) {},
		Resolve: (&theme.Resolver{Themes: themes, Detected: theme.Dark}).Resolve, KeepTheme: nil,
		Kept:   func() theme.Pick { return theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeAuto} },
		Folder: "~/Music",
	})
	w.Land(w.Count()())

	return w
}

// subsonicWith returns the Add Navidrome / Subsonic dialog its board shows, with the address given.
//
// It gets there through the keys and clicks a user would give it:
//   - the server's address and user filled in.
//   - the twelve characters of the password typed.
//   - a test that connected to Navidrome 0.58 with 2,104 albums.
//   - the focus on the control given, by the name [accountdialog.Dialog.Control] takes.
//
// Parameters:
//   - t: the test.
//   - address: the server's address.
//   - focus: the control in focus.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func subsonicWith(t *testing.T, address, focus string) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(accountdialog.Deps{Accounts: accountstest.NewAccounts(t), Run: designtest.Run(t)},
		kind.Subsonic())

	d.Paste(address)
	d.Click(d.Control(signin.FieldUser))
	d.Paste("nick")
	d.Click(d.Control(signin.FieldPassword))
	d.Paste(designtest.BoardPassword)

	test, _ := d.Click(d.Control(accountdialog.TestControl))
	require.NotNil(t, test)

	_, _, ok := d.Land(test())
	require.True(t, ok)

	d.Click(d.Control(focus))

	return d
}

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows.
//
// It holds the server's address and the code waiting for approval, with the focus on Use password.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func jellyfinBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Jellyfin.Hold = true

	d := accountdialog.New(accountdialog.Deps{Parent: t.Context(), Accounts: accts, Run: designtest.Run(t)},
		kind.Jellyfin())
	d.Paste(accountstest.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "4 8 2 1 9 3", "the code shows")

	d.Key(keymap.NextFocus, "")

	t.Cleanup(d.Release)

	return d
}

// plexBoard returns the Link Plex dialog its board shows.
//
// The code waits for approval with 14:32 left by [library.BoardNow], and the focus is on Copy link.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func plexBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Plex.Hold = true

	at := library.BoardNow()
	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: designtest.Run(t), Now: func() time.Time { return at },
	}, kind.Plex())

	_, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	at = at.Add(plextest.LinkExpiresIn*time.Second - accountstest.BoardPlexLeft)
	require.Contains(t, drawnDialog(t, d), "expires in 14:32")

	t.Cleanup(d.Release)

	return d
}

// keyringBoard returns the No keyring available dialog as its board shows it.
//
// It asks for adding a Jellyfin server, with the encrypted file chosen.
//
// Returns:
//   - *keyringdialog.Dialog[tea.Msg]: the dialog.
func keyringBoard() *keyringdialog.Dialog[tea.Msg] {
	return keyringdialog.New[tea.Msg](ask.AddSourceMsg{Kind: kind.Jellyfin().Name}, keyringdialog.FileControl,
		keyringdialog.WordsFor("linux"))
}

// themeImportBoard returns the Import theme dialog as its board shows it.
//
// It gets there through the keys a user would give it. The file is named and read, with the field
// in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *themeimportdialog.Dialog: the dialog.
func themeImportBoard(t *testing.T) *themeimportdialog.Dialog {
	t.Helper()

	keeper := settingstest.NewThemeKeeper(settingstest.ThemeImport(t))
	d := themeimportdialog.New(themeimportdialog.Deps{
		Keeper: keeper, Read: keeper.ReadTheme, Run: designtest.Run(t),
	}, settingstest.BuiltinThemes(t))
	d.Paste(settingstest.BoardThemeFile)

	read, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, read)

	_, _, ok := d.Land(read())
	require.True(t, ok)

	return d
}

// TestDialogGapsAreBlank covers every row a dialog names among its gaps holding nothing inside
// its border in each of its states.
//
// So leaving the row out of a short area loses nothing.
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

// TestFittedDialogTakesClicks covers the clicks on a dialog fitted to the compact panel.
//
// Its controls take clicks where they show inside the panel once rows are left out. Over a kept
// light appearance, Dark picks the dark appearance. Skip closes the first run.
func TestFittedDialogTakesClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil, withSettings(t, map[string]string{
			settings.MouseKey: "true", settings.AppearanceKey: theme.ModeLight,
		}))
		fr.Size(80, 24)

		inside := dialog.Area(80, 24)

		for _, control := range []string{appearanceRow, "Skip", welcomeStartCopy} {
			_, row := fr.Cell(control)
			assert.True(t, row >= inside.Row && row < inside.Row+inside.Height, "%s at row %d", control, row)
		}

		require.Equal(t, theme.ModeLight, pickedAppearance(t, fr.Rig), "the kept appearance is picked")

		col, row := fr.Cell(appearanceRow)
		fr.Click(col+darkCol, row)
		assert.Equal(t, theme.ModeDark, pickedAppearance(t, fr.Rig))

		fr.Click(fr.Cell("Skip"))
		assert.NotContains(t, fr.Frame(), welcomeTitle, "Skip closed the first run")
	})
}

// pickedAppearance returns the appearance the Welcome dialog's appearance row shows picked.
//
// The picked one of Auto, Dark and Light is the one whose first cell shows in another style than
// the others'.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the appearance: auto, dark or light.
func pickedAppearance(t *testing.T, r *rig.Rig) string {
	t.Helper()

	col, row := r.Cell(appearanceRow)
	styled := r.Rows()[row]
	paints := map[string][]string{}

	for mode, at := range map[string]int{theme.ModeAuto: 0, theme.ModeDark: darkCol, theme.ModeLight: lightCol} {
		paint := designtest.CellStyle(t, styled, col+at)
		paints[paint] = append(paints[paint], mode)
	}

	for _, modes := range paints {
		if len(modes) == 1 && len(paints) > 1 {
			return modes[0]
		}
	}

	require.Failf(t, "no appearance picked", "%v", paints)

	return ""
}
