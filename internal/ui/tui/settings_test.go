// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// errDiskFull is a write failure of the fake theme keeper.
var errDiskFull = errors.New("no space left on device")

// TestSettingsOpenSources covers Open Sources view: the Settings view closes and the Sources
// view opens in its place.
func TestSettingsOpenSources(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	update(m, settingsview.ActionMsg{Arg: "", Act: settingsview.ActionOpenSources})
	assert.Nil(t, m.view.settings)
	assert.Equal(t, tabSources, m.view.tab)
}

// TestSettingsWelcomeAgain covers Show the welcome again: ui.first_run is on again and the
// Welcome dialog shows in place of the Settings view.
func TestSettingsWelcomeAgain(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, func(opts *modelOptions) { opts.Setup = newFakeSetup() })

	_, err := cfg.Set(t.Context(), settings.FirstRunKey, []string{"false"})
	require.NoError(t, err)

	update(m, settingsview.ActionMsg{Arg: "", Act: settingsview.ActionWelcome})
	assert.Nil(t, m.view.settings)
	require.NotNil(t, m.view.welcome)

	on, err := settings.Get(t.Context(), cfg, settings.FirstRun)
	require.NoError(t, err)
	assert.True(t, on)
	assert.Equal(t, []string{caption.FirstRunLabel}, crumbsOf(&m.view))
}

// TestSettingsRescan covers Rescan now going through the running gofi's scanner. A model without
// one scans nothing. A failed scan is logged.
func TestSettingsRescan(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	assert.Nil(t, m.rescanLibrary(), "nothing to scan with")

	var logs bytes.Buffer

	scanner := mocks.NewMockLibraryScanner(t)
	scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(source.ScanResult{}, scan.ErrScanning).Once()

	m.opts.Hooks.Scanner, m.log = scanner, zerolog.New(&logs)

	update(m, settingsview.ActionMsg{Arg: "", Act: settingsview.ActionRescan})
	assert.Contains(t, logs.String(), scan.ErrScanning.Error())

	logs.Reset()
	update(m, libraryRescannedMsg{err: context.Canceled})
	assert.Empty(t, logs.String(), "a canceled scan is not logged")
}

// TestSettingsMsgsWithoutTheView covers the Settings view's messages once it closed: they are
// taken and dropped, and a failed change is still logged.
func TestSettingsMsgsWithoutTheView(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	m.closeSettings()

	var logs bytes.Buffer

	m.log = zerolog.New(&logs)

	for _, msg := range []any{
		settingsview.ReadMsg{Err: nil},
		settingsview.WrittenMsg{Err: errFake},
		settingsview.LinksMsg{Err: nil},
		scrobbleChangedMsg{},
		settingsview.DesktopMsg{},
	} {
		cmd, ok := m.settingsMsg(msg)
		assert.True(t, ok, "%T", msg)
		assert.Nil(t, cmd, "%T", msg)
	}

	assert.Contains(t, logs.String(), errFake.Error())

	_, ok := m.settingsMsg(tuiview.ChangedMsg{Kind: changes.KindStations})
	assert.False(t, ok)

	m.openFolderDialog()
	m.openRemoveFolder("/a")
	m.openScrobbleUnlink(scrobble.Lastfm)
	assert.Nil(t, m.view.dialog, "no dialog opens without the view")
}

// TestSavePick covers both settings being written, and a failed write wrapped with its cause.
func TestSavePick(t *testing.T) {
	t.Parallel()

	store := designtest.NewSettingsStore()

	require.NoError(t, savePick(t.Context(), store, theme.Pick{Name: "nord", Mode: theme.ModeDark}))
	assert.Equal(t, []string{"ui.theme=nord", "ui.appearance=dark"}, store.Writes())

	failed := errors.New("database is locked")
	store = designtest.NewSettingsStore()
	store.Err = failed

	err := savePick(t.Context(), store, theme.Pick{Name: "nord", Mode: theme.ModeDark})
	require.ErrorIs(t, err, failed)
	assert.Contains(t, err.Error(), "keep theme")
	assert.Len(t, store.Writes(), 2, "a failed theme write still writes the appearance")
}

// TestSettingsKeepsPicks covers enter in the Settings view keeping the pick in the settings, and
// a model without settings keeping it for the session only.
func TestSettingsKeepsPicks(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, nil)

	press(t, m, keyCode(tea.KeyDown))
	update(m, tea.KeyPressMsg{Code: tea.KeyEnter})

	name, err := cfg.Get(t.Context(), settings.ThemeKey)
	require.NoError(t, err)
	assert.Equal(t, "gofi", name.Text)

	mode, err := cfg.Get(t.Context(), settings.AppearanceKey)
	require.NoError(t, err)
	assert.Equal(t, theme.ModeLight, mode.Text)

	none, _ := fullTestModel(t)
	press(t, none, keyRune(','))
	press(t, none, keyCode(tea.KeyDown))
	assert.Nil(t, press(t, none, keyCode(tea.KeyEnter)), "without a store the keep writes nothing")
}

// exportRig returns a mouse rig at 120x36 with the Settings view open and keeper writing its
// themes.
func exportRig(t *testing.T, keeper ThemeKeeper) *mouseRig {
	t.Helper()

	rig := newMouseRig(t, 120, 36)
	rig.m.opts.ThemeFiles = keeper

	drain(t, rig.m, send(rig.m, keyRune(',')))
	require.NotNil(t, rig.m.view.settings)

	return rig
}

// TestThemeExport covers a click on Export… writing the theme under the Settings view's cursor. An
// info toast names the theme over the file's path. A failure shows an error toast that points at
// the log, which holds the failure.
func TestThemeExport(t *testing.T) {
	t.Parallel()

	// tests lists what the keeper gives with the toast that follows.
	tests := []struct {
		err   error
		name  string
		path  string
		kind  toast.Kind
		title string
		body  string
	}{
		{
			name: "written", path: "~/.config/gofi/themes/exported/gofi-dark.toml", kind: toast.Info,
			title: "Exported gofi Dark", body: "~/.config/gofi/themes/exported/gofi-dark.toml",
		},
		{
			name: "failed", err: errDiskFull, kind: toast.Error, title: "Could not export theme",
			body: "Details in gofi.log",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			keeper := &fakeThemeKeeper{exportErr: tt.err, exportPath: tt.path}
			rig := exportRig(t, keeper)
			chosen, ok := rig.m.view.settings.Current()
			require.True(t, ok)

			col, row := rig.cellOf(t, "Export…", 0)
			msg := rig.clickMsg(t, col, row)
			require.IsType(t, settingsview.ExportedMsg{}, msg)
			assert.Equal(t, []*theme.Theme{chosen}, keeper.exported, "the theme under the cursor")

			send(rig.m, msg)

			shown := rig.m.view.toasts.Shown()
			require.Len(t, shown, 1)
			assert.Equal(t, tt.kind, shown[0].Kind)
			assert.Equal(t, tt.title, shown[0].Title)
			assert.Equal(t, tt.body, shown[0].Body)
		})
	}
}

// TestThemeExportLog covers a failed export logged once with its error.
func TestThemeExportLog(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.landThemeExported(&settingsview.ExportedMsg{Err: errDiskFull, Name: "gofi Dark", Path: ""})

	assert.Equal(t, 1, strings.Count(rig.log.String(), "could not export the theme"))
	assert.Contains(t, rig.log.String(), errDiskFull.Error())
}

// TestThemeExportLongPath covers a path too long for the toast, cut from its start so the
// file's name shows.
func TestThemeExportLongPath(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	path := "~/.config/gofi/themes/exported/catppuccin-macchiato-imported-2.toml"

	rig.model.landThemeExported(&settingsview.ExportedMsg{Err: nil, Name: "Catppuccin Macchiato", Path: path})

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.BodyWidth, canvas.Width(shown[0].Body))
	assert.True(t, strings.HasPrefix(shown[0].Body, "…"), "the start is cut: %q", shown[0].Body)
	assert.True(t, strings.HasSuffix(shown[0].Body, "/catppuccin-macchiato-imported-2.toml"), "%q", shown[0].Body)
}

// TestThemeExportNothing covers the exports that write nothing: with the Settings view closed,
// and with nothing to write themes with.
func TestThemeExportNothing(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{}
	closed := newFlowRig(t, false)
	closed.model.opts.ThemeFiles = keeper

	cmd, ok := pointClick(closed.model, settingsview.ExportZone{})
	assert.False(t, ok, "the Settings view is closed")
	assert.Nil(t, cmd)

	none := exportRig(t, nil)

	cmd, ok = pointClick(none.m, settingsview.ExportZone{})
	assert.True(t, ok)
	assert.Nil(t, cmd, "nothing writes themes")
	assert.Empty(t, keeper.exported)
}

// TestSettingsZones covers the Settings view under the mouse. A click on a theme previews it. The
// wheel moves the cursor and previews the theme under it. A double-click keeps the theme. A click
// on an appearance choice previews that appearance.
func TestSettingsZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "⚙ Settings", 0)

	settings := r.m.view.settings
	require.NotNil(t, settings)

	r.clickText(t, "Catppuccin Latte", 0)

	shown, ok := settings.Current()
	require.True(t, ok)
	assert.Equal(t, "Catppuccin Latte", shown.Name)
	assert.Equal(t, "catppuccin-latte", r.m.palette.Theme.ID, "the click previews the theme")

	col, row := r.cellOf(t, "Catppuccin Latte", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)

	shown, _ = settings.Current()
	assert.NotEqual(t, "Catppuccin Latte", shown.Name, "the wheel moves the cursor")

	r.doubleClick(t, col, row)

	shown, _ = settings.Current()
	assert.Equal(t, "Catppuccin Latte", shown.Name)

	r.m.closeSettings()
	assert.Equal(t, "catppuccin-latte", r.m.palette.Theme.ID, "the double-click keeps the theme")

	r.clickText(t, "⚙ Settings", 0)

	_, choice := r.cellOf(t, "Auto", 0)
	col, row = r.cellIn(t, " Light ", choice, 0)
	r.click(t, col, row)
	assert.Equal(t, theme.ModeLight, r.m.opts.Appearance)
	assert.Contains(t, r.rows()[choice], "Light")
}

// TestSettingsZonesWithoutTheView covers clicks, double-clicks and the wheel on the Settings
// view's zones once it closed: no view takes them.
func TestSettingsZonesWithoutTheView(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	m.closeSettings()

	for _, zone := range []any{
		settingsview.SectionZone{Section: settingsview.SectionPlayback},
		settingsview.LineZone{Stop: 0},
		settingsview.PillZone{Stop: 0, Pill: 0},
		settingsview.StepZone{Stop: 0, By: 1},
		settingsview.ButtonZone{Stop: 0, Button: 0},
		settingsview.ThemeRowZone{Index: 0},
	} {
		cmd, ok := pointClick(m, zone)
		assert.False(t, ok, "%T", zone)
		assert.Nil(t, cmd, "%T", zone)
	}

	_, ok := pointDoubleClick(m, settingsview.ThemeRowZone{Index: 0})
	assert.False(t, ok)

	_, ok = pointScroll(m, settingsview.LineZone{Stop: 0}, keymap.Up)
	assert.False(t, ok)
}

// TestSettingsMouse covers the Settings view in the model under the mouse: a click on a section
// of the list opens it and names the breadcrumb, and the wheel over its lines moves the cursor.
func TestSettingsMouse(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	var at tea.Mouse

	for _, zone := range m.pointer.zones {
		if zone.Tag == (settingsview.SectionZone{Section: settingsview.SectionAdvanced}) {
			at = tea.Mouse{X: zone.Col, Y: zone.Row, Button: tea.MouseLeft, Mod: 0}
		}
	}

	require.NotZero(t, at.Y, "the Advanced section takes clicks")

	update(m, tea.MouseClickMsg(at))
	assert.Equal(t, []string{settingsview.Title, "Advanced"}, crumbsOf(&m.view))

	_, used := m.view.settings.Key(keymap.Esc, "")
	assert.True(t, used, "the section's controls have focus, so esc goes back to the section list")

	_, ok := pointScroll(m, settingsview.LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
}

// TestSettingsTyping covers the Terminal picker. Its menu takes the keys. Custom command opens its
// field, where q and ? type rather than close the TUI or open the help overlay. A paste goes in,
// and enter writes it.
func TestSettingsTyping(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, nil)

	for _, msg := range runCmds(m.view.settings.OpenSection(settingsview.SectionDesktop)) {
		update(m, msg)
	}

	for range 5 {
		update(m, settingsTypingKey(keymap.Down))
	}

	update(m, settingsTypingKey(keymap.Enter))
	require.True(t, m.view.settings.Typing(), "the Terminal menu takes the keys")

	// The menu lists System default, the terminals found and Custom command, which is last.
	for range 8 {
		update(m, settingsTypingKey(keymap.Down))
	}

	update(m, settingsTypingKey(keymap.Enter))
	require.True(t, m.view.settings.Typing(), "the custom command's field takes the keys")

	for _, key := range []string{"ctrl+u", "q", "?"} {
		_, cmd := m.Update(settingsTypingKey(key))
		assert.NotContains(t, runCmds(cmd), tea.Msg(tea.QuitMsg{}), key)
	}

	assert.False(t, m.view.help.Open, "? types into the field")

	update(m, tea.PasteMsg{Content: " -e"})
	update(m, settingsTypingKey(keymap.Enter))

	value, err := cfg.Get(t.Context(), "desktop.terminal")
	require.NoError(t, err)
	assert.Equal(t, "q? -e", value.Text)
}

// settingsTypingKey returns the key press a key name stands for, typing its text when it is a
// printable character.
func settingsTypingKey(key string) tea.KeyPressMsg {
	switch key {
	case keymap.Down:
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case keymap.Enter:
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	default:
		r := []rune(key)[0]

		return tea.KeyPressMsg{Code: r, Text: key}
	}
}

// pointClick offers a click of a zone to the views the pointer acts on, in their order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointClick(m *Model, tag any) (tea.Cmd, bool) {
	for _, each := range m.pointers() {
		if cmd, ok := each.Click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// pointDoubleClick offers a double-click of a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointDoubleClick(m *Model, tag any) (tea.Cmd, bool) {
	for _, each := range m.pointers() {
		if cmd, ok := each.DoubleClick(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// pointScroll offers a step of the wheel over a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointScroll(m *Model, tag any, key string) (tea.Cmd, bool) {
	for _, each := range m.pointers() {
		if cmd, ok := each.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}
