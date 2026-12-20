// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover_test

import (
	"errors"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/logging"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// What the tests read on the frame of the full layout.
const (
	// fullTop is the row of the full layout's panel tops, below the header.
	fullTop = 1
	// compactTabs is the row of the compact layout's tab strip, below the header.
	compactTabs = 1
	// crumbSep separates the crumbs of the header's breadcrumb.
	crumbSep = " › "
	// crumbStart starts the header's breadcrumb, after the app's name.
	crumbStart = "gofi" + crumbSep
	// removeTitle starts the title of the remove dialog over the server of the sources rig.
	removeTitle = "╭─ Remove Navidrome"
)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// fullRig returns a rig at the 120x36 board's size in the dark appearance, showing the Queue
// board's queue.
//
// A mock controller with no expectations drives it. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *rig.Rig: the rig.
func fullRig(t *testing.T, cfg *rig.Config) *rig.Rig {
	t.Helper()

	r := rig.New(t, cfg)
	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.QueueState()))

	return r
}

// pressed hands the TUI a key and runs the command it starts once, without handing its message
// back to the TUI.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - key: the key, by the name [tea.KeyPressMsg.String] gives it.
//
// Returns:
//   - tea.Msg: the message the command delivers, or nil when the key starts none.
func pressed(t *testing.T, r *rig.Rig, key string) tea.Msg {
	t.Helper()

	cmd := r.Update(r.Key(key))
	if cmd == nil {
		return nil
	}

	return cmd()
}

// crumbs returns the breadcrumb the header shows after the app's name.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the crumbs, the view first.
func crumbs(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	_, trail, ok := strings.Cut(r.Lines()[0], crumbStart)
	require.True(t, ok, "the header shows a breadcrumb")

	trail, _, _ = strings.Cut(trail, "  ")

	return strings.Split(trail, crumbSep)
}

// shownTheme returns the ID of the built-in theme the TUI paints in, read from the ground of the
// frame's first cell.
//
// That cell is the header's in the full layout and the window's in the mini one.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the theme's ID, or "" when no built-in theme paints the cell.
func shownTheme(t *testing.T, r *rig.Rig) string {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	cell := designtest.CellStyle(t, r.Rows()[0], 0)

	for _, th := range themes {
		pal := style.New(th)

		for _, ground := range []theme.Token{theme.Surface, theme.Background} {
			if cell == designtest.SGR(pal.Style(theme.Text, ground, false)) {
				return th.ID
			}
		}
	}

	return ""
}

// selectedStyle returns the escape sequence of the focused selection in a built-in theme, as a
// focused list draws the row under its cursor.
//
// Parameters:
//   - t: the test.
//   - id: the theme's ID.
//
// Returns:
//   - string: the escape sequence.
func selectedStyle(t *testing.T, id string) string {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	for _, th := range themes {
		if th.ID == id {
			pal := style.New(th)

			return designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true))
		}
	}

	require.Failf(t, "no built-in theme", "%q", id)

	return ""
}

// rowWith returns the row the text first shows on, as the terminal gets it with its styles.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
//
// Returns:
//   - string: the row.
func rowWith(r *rig.Rig, text string) string {
	_, row := r.Cell(text)

	return r.Rows()[row]
}

// sourcesRig returns a 120x36 rig over the local files and one server, whose Sources view changes
// them through a fake admin.
//
// A mock controller with no expectations drives it. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func sourcesRig(t *testing.T) *rig.Rig {
	t.Helper()

	admin := accountstest.NewSourceAdmin()
	admin.Setting = secrets.BackendKeyring
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}
	lineup := rig.Over(rig.ListingBrowser(source.LocalKey, 2, 2), rig.ListingBrowser(designtest.ServerKey, 3, 3))
	lineup[0].Status = source.StatusConnected
	lineup[1].Searcher, lineup[1].Test = tested, tested.Test
	lineup[1].Key, lineup[1].Name, lineup[1].Kind, lineup[1].Label = designtest.ServerKey, "Navidrome",
		accounts.KindSubsonic, "Subsonic"

	r := rig.New(t, &rig.Config{
		Settings: nil,
		Options:  func(opts *assembly.Options) { opts.Accounts, opts.Backend = admin, admin },
		Sources:  lineup,
	})
	r.Size(120, 36)

	return r
}

// storedText returns the text of a setting the session keeps.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - key: the setting's name.
//
// Returns:
//   - string: the setting's text.
func storedText(t *testing.T, r *rig.Rig, key string) string {
	t.Helper()

	value, err := r.Session.Settings.Get(t.Context(), key)
	require.NoError(t, err)

	return value.Text
}

// TestNowPlayingInModel covers the Now playing view in the model:
//   - o opens it over the Artists tab, whose breadcrumb, tab and sidebar row give way to it.
//   - the arrows seek rather than move between the hidden tab's columns.
//   - the hidden tab's other keys do nothing.
//   - the settings key opens Settings in its place.
//   - a tab key closes it and opens that tab.
func TestNowPlayingInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t, &rig.Config{})

		r.Press("1")

		artists := r.Rows()

		assert.True(t, slices.ContainsFunc(r.Lines()[fullTop+1:9], func(row string) bool {
			return strings.HasPrefix(row, "│▎")
		}), "the sidebar selects the Artists row")

		r.Size(80, 24)
		assert.Equal(t, selectedStyle(t, "gofi-dark"), designtest.StyleAt(t, r.Rows()[compactTabs], "Artists"),
			"the tab strip highlights the Artists tab")

		r.Press("o")
		assert.NotEqual(t, selectedStyle(t, "gofi-dark"), designtest.StyleAt(t, r.Rows()[compactTabs], "Artists"),
			"the Artists tab gives way")

		r.Size(120, 36)

		frame := r.Lines()
		require.Contains(t, frame[fullTop], "╮╭─ Now playing ")

		assert.Equal(t, []string{"Now playing"}, crumbs(t, r))

		for row := fullTop + 1; row <= 8; row++ {
			assert.False(t, strings.HasPrefix(frame[row], "│▎"), "row %d selects no view", row)
		}

		r.Ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Once()

		assert.Nil(t, pressed(t, r, keymap.Right), "right seeks")

		// The mock expects no Add. A key that the hidden tab handled would fail the test.
		assert.Nil(t, pressed(t, r, "a"))

		r.Press(keymap.Esc)
		assert.Equal(t, artists, r.Rows(), "the hidden columns stay put")

		r.Press("o")
		require.Contains(t, r.Lines()[fullTop], "╮╭─ Now playing ")

		r.Press(keymap.Settings)
		frame = r.Lines()
		assert.NotContains(t, frame[fullTop], "╮╭─ Now playing ")
		require.Contains(t, frame[fullTop], "╮╭─ Settings ", "the settings key opens Settings in its place")

		r.Press("o")
		frame = r.Lines()
		assert.NotContains(t, frame[fullTop], "╮╭─ Settings ", "the Now playing key closes Settings")
		require.Contains(t, frame[fullTop], "╮╭─ Now playing ")

		r.Press("3")
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Now playing ")
		assert.Equal(t, []string{"Tracks"}, crumbs(t, r))

		r.Press("o")
		r.Press(keymap.Esc)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Now playing ", "esc closes it")
	})
}

// TestSettingsInModel covers the Settings view in the model:
//   - the settings key opens it on the theme in use, with its breadcrumb and the sidebar's Settings
//     row selected.
//   - a move previews the theme under the cursor in the whole TUI.
//   - esc puts the kept theme back.
//   - esc again goes back to the section list, and esc once more closes the view.
//   - a tab key closes it after putting back a preview.
//   - enter keeps a preview, which the settings keep.
func TestSettingsInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t, &rig.Config{})

		r.Press(keymap.Settings)

		frame := r.Lines()
		require.Contains(t, frame[fullTop], "╮╭─ Settings ")

		assert.Equal(t, []string{caption.SettingsLabel, caption.AppearanceCopy}, crumbs(t, r))
		assert.True(t, strings.HasPrefix(frame[layout.PanelHeight(36)-1], "│▎ ⚙ Settings"), "the Settings row is selected")
		assert.Equal(t, "gofi-dark", shownTheme(t, r))

		r.Press(keymap.Down)
		assert.Equal(t, "gofi-light", shownTheme(t, r), "the preview paints the whole TUI")

		r.Press(keymap.Esc)
		assert.Equal(t, "gofi-dark", shownTheme(t, r), "esc puts the kept theme back")
		require.Contains(t, r.Lines()[fullTop], "╮╭─ Settings ", "esc with a preview keeps the view open")

		r.Press(keymap.Esc)
		require.Contains(t, r.Lines()[fullTop], "╮╭─ Settings ",
			"esc with nothing to put back goes back to the section list")

		assert.Equal(t, selectedStyle(t, "gofi-dark"),
			designtest.StyleAt(t, rowWith(r, "▎ "+caption.AppearanceCopy), caption.AppearanceCopy),
			"the section list has focus, so the view leaves esc to the model")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Settings ", "esc in the section list closes the view")

		r.Press(keymap.Settings, keymap.Down, panelview.TabQueue.Key())
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Settings ")
		assert.Equal(t, []string{"Queue"}, crumbs(t, r))
		assert.Equal(t, "gofi-dark", shownTheme(t, r), "leaving the view puts the preview back")

		r.Press(keymap.Settings, keymap.Down, keymap.Enter, keymap.Settings)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Settings ")
		assert.Equal(t, "gofi-light", shownTheme(t, r), "the kept theme stays")

		kept := theme.Pick{Name: storedText(t, r, settings.ThemeKey), Mode: storedText(t, r, settings.AppearanceKey)}
		assert.Equal(t, theme.Pick{Name: "gofi", Mode: theme.ModeLight}, kept, "the keep writes the settings")
	})
}

// TestSettingsFollowsTheTerminal covers the Settings view while the terminal reports its
// background.
//
// The view previews auto with the appearance the terminal reports.
func TestSettingsFollowsTheTerminal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t, &rig.Config{Settings: map[string]string{settings.AppearanceKey: theme.ModeAuto}})

		r.Press(keymap.Settings)
		r.Send(tea.BackgroundColorMsg{Color: color.White})

		require.Contains(t, r.Lines()[fullTop], "╮╭─ Settings ")

		assert.Equal(t, selectedStyle(t, "gofi-light"), designtest.StyleAt(t, rowWith(r, "● gofi Light"), "gofi Light"),
			"the cursor follows auto to gofi Light")
	})
}

// TestCoversCloseInTheMiniLayout covers a resize to the mini layout closing the Now playing and the
// Settings views, which only the compact and full layouts draw.
//
// The resize also puts back a theme preview.
func TestCoversCloseInTheMiniLayout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t, &rig.Config{})

		r.Press(keymap.Settings, keymap.Down)
		require.Equal(t, "gofi-light", shownTheme(t, r))

		r.Size(37, 12)
		assert.Equal(t, "gofi-dark", shownTheme(t, r))

		r.Size(layout.FullMinWidth, 36)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Settings ")

		r.Press("o")
		require.Contains(t, r.Lines()[fullTop], "╮╭─ Now playing ")

		r.Size(37, 12)
		r.Size(layout.FullMinWidth, 36)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Now playing ")

		r.Size(37, 12)
		r.Press("o")
		r.Size(layout.FullMinWidth, 36)
		assert.NotContains(t, r.Lines()[fullTop], "╮╭─ Now playing ", "the mini layout opens no view")
	})
}

// TestCoversLeaveTheRemoveDialog covers the Sources view's remove dialog keeping every key from
// what covers the open tab.
//
// The o key and the settings key open nothing over it. The esc key closes the dialog rather than
// dismiss a toast.
func TestCoversLeaveTheRemoveDialog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := sourcesRig(t)

		r.Press(panelview.TabSources.Key(), "j", "x")
		require.Contains(t, r.Frame(), removeTitle)

		// The toast's timer does not run here. Only a key could take the toast away.
		r.Update(ask.ToastMsg{Err: nil, Title: ask.PlayTitle, Body: ask.FailureBody(nil), Kind: ask.Error})
		require.Equal(t, 1, strings.Count(r.Frame(), ask.PlayTitle))

		r.Press("o", keymap.Settings)
		frame := r.Lines()
		assert.NotContains(t, frame[fullTop], "╮╭─ Now playing ")
		assert.NotContains(t, frame[fullTop], "╮╭─ Settings ")
		assert.Contains(t, r.Frame(), removeTitle, "the dialog keeps the keys")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), removeTitle, "esc closes the dialog")
		assert.Equal(t, 1, strings.Count(r.Frame(), ask.PlayTitle), "the toast stays")
	})
}

// TestCoversKeepTheTabMenu covers a menu of the open tab's view while the Settings view shows in
// the tab's place.
//
// The Settings view opened over the Sources view's add source menu takes the keys. The settings
// key closes it rather than reaching the hidden menu, which shows again with the Sources view.
func TestCoversKeepTheTabMenu(t *testing.T) {
	t.Parallel()

	// addMenuEntry is the add source menu's entry for the kind the sources rig adds.
	const addMenuEntry = "Navidrome / Subsonic"

	synctest.Test(t, func(t *testing.T) {
		r := sourcesRig(t)

		r.Press(panelview.TabSources.Key(), keymap.New)
		require.Contains(t, r.Frame(), addMenuEntry, "the add source menu opens")

		r.Send(panelview.OpenSettingsMsg{Section: panelview.SettingsLibrary})
		require.Equal(t, []string{caption.SettingsLabel, "Library"}, crumbs(t, r))

		r.Press(keymap.Settings)
		assert.Equal(t, []string{"Sources"}, crumbs(t, r), "the settings key closes the Settings view")
		assert.Contains(t, r.Frame(), addMenuEntry, "the menu shows again")
	})
}

// TestHelpOverTheWelcome covers the help overlay's group of the open view while the first run's
// Welcome dialog shows in the open tab's place.
//
// The Welcome dialog does not hide the view's group, so the help opened on the Sources view keeps
// its SOURCES keys.
func TestHelpOverTheWelcome(t *testing.T) {
	t.Parallel()

	// removeEntry is the help's row for the Sources view's remove key, in its SOURCES group.
	const removeEntry = "x       remove"

	synctest.Test(t, func(t *testing.T) {
		r := sourcesRig(t)

		r.Press(panelview.TabSources.Key(), keymap.Help)
		require.Contains(t, r.Frame(), removeEntry, "the help names the Sources view's keys")

		r.Send(ask.WelcomeMsg{})
		require.Equal(t, []string{caption.FirstRunLabel}, crumbs(t, r), "the Welcome dialog shows")
		assert.Contains(t, r.Frame(), removeEntry)
	})
}

// TestLogKey covers the log key. With a failure's toast showing, it opens Settings on its Log
// section with the cursor on the failure's entry, though a newer entry is logged, and takes the
// toast away. With Settings open and no toast, it shows the Log section on the newest entry.
func TestLogKey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		recent := logging.NewRecent()
		log := zerolog.New(recent)
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil, Recent: recent, Log: &log})
		r.Size(120, 36)

		failed := cause.Mark(errors.New("lookup media.example.com: no such host"), cause.Lookup)
		r.Update(ask.ToastMsg{Err: failed, Title: ask.PlayTitle, Body: ask.FailureBody(failed), Kind: ask.Error})
		require.Contains(t, r.Frame(), "Server name not found · L shows the log")

		log.Warn().Msg("later")
		r.Press(keymap.Log)

		frame := r.Frame()
		assert.Contains(t, frame, "Settings › Log")
		assert.Contains(t, frame, "warning · view action failed", "the details of the failure's entry")
		assert.NotContains(t, frame, "Server name not found", "the toast is taken away")

		r.Press(keymap.Log)
		assert.Contains(t, r.Frame(), "warning · later", "the newest entry")
	})
}
