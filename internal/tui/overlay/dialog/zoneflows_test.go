// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// stationURL is the address of the station the Add station tests add.
const stationURL = "https://icecast.radiofrance.fr/fip-hifi.aac"

// clickLabel clicks the label of a field of the dialog on top, at its first letter.
//
// Parameters:
//   - r: the rig.
//   - label: the label.
func clickLabel(r *rig.Rig, label string) {
	col, row := r.Cell("  " + label + " ")
	r.Click(col+2, row)
}

// clickFill clicks the fill of a field of the dialog on top, the row under its label.
//
// Parameters:
//   - r: the rig.
//   - label: the field's label.
func clickFill(r *rig.Rig, label string) {
	col, row := r.Cell("  " + label + " ")
	r.Click(col+2, row+1)
}

// TestFlowDialogClicks covers the mouse over the Add Navidrome / Subsonic dialog.
//
// A click on a field's label or fill focuses the field. A click on Test tests the login. The clicks
// and the wheel outside the dialog are dropped. A click on Cancel closes the dialog.
func TestFlowDialogClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil, withSettings(t, map[string]string{settings.MouseKey: "true"}))
		fr.Press(panelview.TabSources.Key())
		openFlow(fr.Rig, ask.AddSourceMsg{Kind: accounts.KindSubsonic})
		require.Contains(t, fr.Frame(), subsonicTitle)
		require.Contains(t, fieldRow(t, fr.Rig, "Server URL"), cursor, "the dialog opens on the address")

		clickFill(fr.Rig, "Password")
		assert.Contains(t, fieldRow(t, fr.Rig, "Password"), cursor, "a click on the fill focuses the field")
		assert.NotContains(t, fieldRow(t, fr.Rig, "Server URL"), cursor)

		clickLabel(fr.Rig, "Username")
		assert.Contains(t, fieldRow(t, fr.Rig, "Username"), cursor, "a click on the label focuses the field")
		assert.NotContains(t, fieldRow(t, fr.Rig, "Password"), cursor)

		fr.Send(tea.PasteMsg{Content: "nick"})
		clickFill(fr.Rig, "Password")
		fr.Send(tea.PasteMsg{Content: designtest.BoardPassword})
		clickLabel(fr.Rig, "Server URL")
		fr.Send(tea.PasteMsg{Content: "https://music.home.lan"})

		fr.Click(fr.Cell("Test    Use API key"))
		assert.Contains(t, fr.Frame(), "Connected · Navidrome 0.58 · 2,104 albums")

		active := sidebarSources(fr.Rig)
		fr.Click(fr.Cell("● Zed"))
		assert.Equal(t, active, sidebarSources(fr.Rig), "a click outside the dialog is dropped")
		assert.Contains(t, fr.Frame(), subsonicTitle)

		before := fr.Frame()
		fr.Send(tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, before, fr.Frame(), "a dialog without a list drops the wheel")

		fr.Click(fr.Cell("Cancel    Add source"))
		assert.NotContains(t, fr.Frame(), subsonicTitle)
	})
}

// TestYouTubeMenuFollowsPointer covers the pointer over the open browser menu of Add YouTube:
//   - gofi asks the terminal to report every move of the pointer while the menu shows, and to go
//     back to moves with a button held once it closes.
//   - the entry under the pointer takes the menu's cursor, so enter chooses it.
//   - a move over anything else leaves the cursor on its entry.
func TestYouTubeMenuFollowsPointer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil, withYouTube(newFakeYouTube(t)),
			withSettings(t, map[string]string{settings.MouseKey: "true"}))
		fr.Run(openFlow(fr.Rig, ask.AddSourceMsg{Kind: accounts.KindYouTube}))
		require.Contains(t, fr.Frame(), "╭─ Add YouTube")

		// The Browser cookies row checked, then the browser picker's menu opened.
		fr.Press(keymap.Space, keymap.NextFocus)

		opened := fr.Send(fr.Key(keymap.Enter))
		require.Contains(t, fr.Frame(), "│ Zen ", "the browser menu shows")
		assert.Contains(t, opened, ansi.SetModeMouseAnyEvent, "an open menu follows the pointer")

		col, row := fr.Cell("│ Zen ")

		moved := fr.Send(tea.MouseMotionMsg{X: col + 2, Y: row, Button: tea.MouseNone, Mod: 0})
		assert.NotContains(t, moved, ansi.SetModeMouseAnyEvent, "the terminal is asked once")

		fr.Send(tea.MouseMotionMsg{X: 1, Y: 1, Button: tea.MouseNone, Mod: 0})

		closed := fr.Send(fr.Key(keymap.Enter))
		assert.Contains(t, closed, ansi.ResetModeMouseAnyEvent+ansi.SetModeMouseButtonEvent,
			"a closed menu leaves the pointer's moves to the terminal")

		chosen := fr.Frame()
		assert.NotContains(t, chosen, "│ Zen ", "enter closed the menu")
		assert.Contains(t, chosen, "Zen", "enter chose the entry under the pointer")
		assert.NotContains(t, chosen, "Brave")
	})
}

// TestStationDialogClicks covers a click on the Add station dialog's field focusing it and one
// on Add station adding the station.
func TestStationDialogClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, false, nil, withSettings(t, map[string]string{settings.MouseKey: "true"}))
		fr.Send(ask.AddStationMsg{})
		require.Contains(t, fr.Frame(), "╭─ Add station")
		require.NotContains(t, fieldRow(t, fr.Rig, "Stream URL"), cursor, "the dialog opens on the name")

		clickLabel(fr.Rig, "Stream URL")
		assert.Contains(t, fieldRow(t, fr.Rig, "Stream URL"), cursor)

		fr.Send(tea.PasteMsg{Content: stationURL})
		clickLabel(fr.Rig, "Name")
		fr.Send(tea.PasteMsg{Content: "FIP"})
		col, row := fr.Cell("Cancel    Add station")
		fr.Click(col+len("Cancel    "), row)

		assert.NotContains(t, fr.Frame(), "╭─ Add station")
		assert.Equal(t, []string{"FIP=" + stationURL}, fr.stations.Added)
	})
}

// TestWelcomeClicks covers the mouse over the first run.
//
// A click on a folder focuses it, and one on an appearance picks it. A click on Navidrome opens its
// dialog, whose clicks then go to it alone while the first run's are dropped. A click on Skip
// closes the first run. A click on the sidebar is dropped while the first run shows.
func TestWelcomeClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil, withSettings(t, map[string]string{
			settings.MouseKey: "true", settings.AppearanceKey: theme.ModeLight,
		}))
		require.Equal(t, theme.ModeLight, pickedAppearance(t, fr.Rig), "the kept appearance is picked")

		col, row := fr.Cell(appearanceRow)
		fr.Click(col+darkCol, row)
		assert.Equal(t, theme.ModeDark, pickedAppearance(t, fr.Rig))
		require.NotContains(t, fr.Frame(), "~/Music"+cursor, "the appearance takes the focus")

		fr.Click(fr.Cell("~/Music"))
		assert.Contains(t, fr.Frame(), "~/Music"+cursor, "a click on the folder focuses it")

		require.NotContains(t, fr.Frame(), "Catppuccin")
		fr.Click(fr.Cell("gofi Dark ▾"))
		assert.Contains(t, fr.Frame(), "Catppuccin", "a click on the picker picks the next theme")

		header := welcomeHeader(fr.Rig)
		fr.Click(fr.Cell("⚙ Settings"))
		assert.Equal(t, header, welcomeHeader(fr.Rig), "a click on the sidebar is dropped")
		assert.Contains(t, fr.Frame(), welcomeTitle)

		startCol, startRow := fr.Cell(welcomeStartCopy)

		fr.Click(fr.Cell("+ Navidrome"))
		require.Contains(t, fr.Frame(), "╭─ "+subsonicTitle)

		fr.Click(startCol, startRow)
		assert.Contains(t, fr.Frame(), "╭─ "+subsonicTitle, "Start under the dialog takes no click")

		fr.Press(keymap.Esc)
		assert.Contains(t, fr.Frame(), welcomeTitle, "the first run stays under the dialog")
		fr.setup.AssertNotCalled(t, "KeepFolders", mock.Anything, mock.Anything)

		fr.Click(fr.Cell("Skip"))
		assert.NotContains(t, fr.Frame(), welcomeTitle)
	})
}

// TestHostEditorZoneOnceClosed covers a click on a zone of the theme editor that reaches the host
// once the editor has closed.
//
// The zone stays the editor's, so no other control takes the click, and the click does nothing.
func TestHostEditorZoneOnceClosed(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	dark, err := theme.Resolve(builtin, theme.FallbackFamily, theme.Dark)
	require.NoError(t, err)

	themes := func() []*theme.Theme { return builtin }
	host := dialog.NewHost(&dialog.HostDeps{
		Runtime: &dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}, Toasts: nil,
		CloseSettings: func() {}, Repaint: func() {},
		Specs: func() []dialog.Spec {
			return []dialog.Spec{themeeditordialog.Spec(&settingstest.ThemeFiles{}, func() {}, themes)}
		},
	})

	_, ok := host.Ask(ask.EditThemeMsg{Theme: dark, InPlace: false}, 120, 36)
	require.True(t, ok)
	require.True(t, host.Opened(), "the theme editor is open")

	cv := canvas.New(120, 36, designtest.Palette(t).Base)
	host.Draw(cv, designtest.Palette(t))

	cancel, marked := designtest.ZoneAt(t, cv, " "+box.CancelCopy+" ")
	require.True(t, marked, "the editor's Cancel button is a zone")

	host.Click(cancel)
	require.False(t, host.Opened(), "Cancel closes an editor with no changes")

	cmd, ok := host.Click(cancel)
	assert.True(t, ok, "the editor's zone is taken while it is closed")
	assert.Nil(t, cmd)
}
