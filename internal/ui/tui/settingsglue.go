// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// scrobbleChangedMsg tells the Settings view that a scrobbling service was linked or unlinked,
// so it reads the links again.
type scrobbleChangedMsg struct{}

// libraryRescannedMsg delivers the outcome of the Library section's Rescan now.
type libraryRescannedMsg struct {
	// err is the failure, or nil.
	err error
}

// settingsSavedMsg reports that a kept pick was written to the settings.
type settingsSavedMsg struct {
	// err is the failed write, or nil.
	err error
}

// Settings a pick holds.
const (
	// themeSetting is the key of the theme setting.
	themeSetting = "ui.theme"
	// appearanceSetting is the key of the appearance setting.
	appearanceSetting = "ui.appearance"
)

// Theme export toast copy. No board shows it, so it follows the toasts the boards show: an info
// toast names the theme and the file, and a failure points at the log.
const (
	// toastExportedTitle comes before the name of a theme written to a file, as in Exported
	// Catppuccin Mocha. The file's path is the body.
	toastExportedTitle = "Exported "
	// toastExportFailedTitle reports a theme that was not written.
	toastExportFailedTitle = "Could not export theme"
)

// The scrobbler's latest report is what the Settings view reads of it.
var _ settingsview.Reporter = (*scrobbleState)(nil)

// openSettings opens the Settings view on the theme settings in use, with its theme list fitted
// to the main panel, and reads the settings its other sections show. A model without a settings
// store keeps what is picked there for the session only.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil without a store.
func (m *Model) openSettings() tea.Cmd {
	deps := settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: m.view.sources, Scrobble: &m.view.scrobble,
		Probe: m.opts.Hooks.Desktop, Terminals: m.opts.Hooks.Terminals, Platform: m.opts.Hooks.Platform,
		Exporter: nil, KeepPick: nil,
		ServiceName: scrobbleName, Apply: m.applyTheme,
		Run: m.run, Dirs: m.opts.Hooks.Dirs, LogLevel: m.opts.Log.GetLevel().String(), Output: m.view.nowPlaying.Output,
		Kept: theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}, Themes: m.opts.Themes, Detected: m.detected,
	}

	if m.opts.Settings != nil {
		deps.Store, deps.Lister, deps.KeepPick = m.opts.Settings, m.opts.Settings, m.keepPick
	}

	if m.opts.Hooks.Scrobble != nil {
		deps.Links = m.opts.Hooks.Scrobble
	}

	if m.opts.ThemeFiles != nil {
		deps.Exporter = m.opts.ThemeFiles
	}

	m.view.settings = settingsview.New(&deps)
	m.view.settings.Resize(panelHeight(m.height))

	return m.view.settings.Load()
}

// closeSettings closes the Settings view, putting back the theme it previews when the preview
// was not kept.
func (m *Model) closeSettings() {
	if m.view.settings == nil {
		return
	}

	m.view.settings.Revert()

	m.view.settings = nil
}

// keepPick keeps a pick in the settings, as the Settings view keeps the theme it previews.
//
// Parameters:
//   - pick: the theme and appearance.
//
// Returns:
//   - tea.Cmd: the writes, which deliver a settingsSavedMsg.
func (m *Model) keepPick(pick theme.Pick) tea.Cmd {
	var store settingsview.Setter = m.opts.Settings

	return m.run(func(ctx context.Context) tea.Msg {
		return settingsSavedMsg{err: savePick(ctx, store, pick)}
	})
}

// drawSettingsTab draws the Settings view's panel, whose New theme… and Import… buttons open
// the model's dialogs.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - vw: the TUI state, which holds the Settings view.
//   - pal: the styles to draw with.
func drawSettingsTab(cv *canvas.Canvas, area *layout.Rect, vw *view, pal *style.Palette) {
	look := settingsview.Look{Zones: &settingsview.Zones{NewTheme: themeNewZone{}, ImportTheme: themeImportZone{}}}

	settingsview.Draw(cv, area, vw.settings, &look, pal)
}

// settingsMsg takes in the messages of the Settings view: what its sections ask of the model,
// the outcomes of the unlink and the rescan they asked for, and the view's own reads and writes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Settings view's.
func (m *Model) settingsMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case settingsview.ActionMsg:
		return m.settingsAct(&msg), true
	case scrobbleUnlinkedMsg:
		m.warn(msg.err, "could not unlink the scrobbling service")

		return scrobbleChanged(), true
	case libraryRescannedMsg:
		if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
			m.log.Warn().Err(msg.err).Msg("could not scan the music folders")
		}

		return nil, true
	default:
		return m.settingsLanded(msg)
	}
}

// settingsLanded takes in what the Settings view read and wrote, the desktop check it ran, and a
// change of the scrobble links, which reads them again. Their failures are logged whether the
// view still shows or not, and they land in the view while it shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read of the links, the read after a failed change, or nil.
//   - bool: whether the message was the Settings view's.
func (m *Model) settingsLanded(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case scrobbleChangedMsg, signin.LinkedMsg:
		if m.view.settings == nil {
			return nil, true
		}

		return m.view.settings.LoadLinks(), true
	case settingsview.ReadMsg:
		m.warn(msg.Err, "could not read the settings")
	case settingsview.WrittenMsg:
		m.warn(msg.Err, "could not change the setting")
	case settingsview.LinksMsg:
		m.warn(msg.Err, "could not read the scrobble links")
	case settingsview.DesktopMsg, settingsview.TerminalsMsg:
		// The check and the terminals land in the view while it shows.
	default:
		return nil, false
	}

	if m.view.settings == nil {
		return nil, true
	}

	cmd, _ := m.view.settings.Update(msg)

	return cmd, true
}

// settingsAct does what a section asked: open the Sources view, show the first run again,
// open a dialog over the view, or scan the music folders. A dialog that keeps credentials or
// removes them opens once the secrets store is open.
//
// Parameters:
//   - msg: the action.
//
// Returns:
//   - tea.Cmd: the command the action starts, or nil.
func (m *Model) settingsAct(msg *settingsview.ActionMsg) tea.Cmd {
	switch msg.Act {
	case settingsview.ActionOpenSources:
		m.closeSettings()

		return m.openTab(tabSources)
	case settingsview.ActionWelcome:
		return m.welcomeAgain()
	case settingsview.ActionAddFolder:
		m.openFolderDialog()
	case settingsview.ActionRemoveFolder:
		m.openRemoveFolder(msg.Arg)
	case settingsview.ActionRescan:
		return m.rescanLibrary()
	case settingsview.ActionLink:
		return m.withSecrets(serverFlow{form: nil, key: msg.Arg, kind: flowScrobbleLink})
	case settingsview.ActionUnlink:
		return m.withSecrets(serverFlow{form: nil, key: msg.Arg, kind: flowScrobbleUnlink})
	default:
		// Every action is listed above.
	}

	return nil
}

// rescanLibrary scans the music folders through the running gofi's scanner, which tells the
// Local card how far it has come and lists the local files again once it changed the index.
//
// Returns:
//   - tea.Cmd: the scan, which delivers a libraryRescannedMsg, or nil when the model has
//     nothing to scan with.
func (m *Model) rescanLibrary() tea.Cmd {
	scanner := m.opts.Hooks.Scanner
	if scanner == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		_, err := scanner.ScanLibrary(ctx, nil)

		return libraryRescannedMsg{err: err}
	})
}

// warn logs a failure of the Settings view, if there was one.
//
// Parameters:
//   - err: the failure, or nil.
//   - what: the log message.
func (m *Model) warn(err error, what string) {
	if err != nil {
		m.log.Warn().Err(err).Msg(what)
	}
}

// welcomeAgain turns ui.first_run back on and opens the first run's Welcome dialog in place of
// the Settings view.
//
// Returns:
//   - tea.Cmd: the write and the count of the dialog's folder, or nil.
func (m *Model) welcomeAgain() tea.Cmd {
	var write tea.Cmd

	if m.view.settings != nil {
		write = m.view.settings.Write(firstRunSetting, "true")
	}

	m.closeSettings()

	m.opts.Welcome = true
	m.openWelcome(m.ctx)

	return tea.Batch(write, m.countWelcome())
}

// landThemeExported reports an export in a toast: an info toast with the file's path, under the
// home directory as ~/ and cut from its start so the file's name shows, or an error toast that
// points at the log, which holds the failure.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the toast's timer.
func (m *Model) landThemeExported(msg *settingsview.ExportedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not export the theme")

		return m.view.toasts.Push(toast.Error, toastExportFailedTitle, toast.LogBody)
	}

	body := canvas.FitTail(shortenHome(msg.Path), toast.BodyWidth)

	return m.view.toasts.Push(toast.Info, toastExportedTitle+msg.Name, body)
}

// settingsClick hands a click to the Settings view when it hit one of the view's sections,
// lines, pills, arrows, buttons, theme rows or appearances.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Settings view's.
func (m *Model) settingsClick(tag any) (tea.Cmd, bool) {
	if m.view.settings == nil {
		return nil, false
	}

	return m.view.settings.Click(tag)
}

// settingsDoubleClick hands a double-click to the Settings view when it hit one of the view's
// theme rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Settings view opens.
func (m *Model) settingsDoubleClick(tag any) (tea.Cmd, bool) {
	if m.view.settings == nil {
		return nil, false
	}

	return m.view.settings.DoubleClick(tag)
}

// settingsScroll hands a step of the wheel to the Settings view when it turned over one of the
// view's lines or theme rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Settings view scrolls.
func (m *Model) settingsScroll(tag any, key string) (tea.Cmd, bool) {
	if m.view.settings == nil {
		return nil, false
	}

	return m.view.settings.Scroll(tag, key)
}

// savePick writes a pick to the settings.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - store: the settings.
//   - pick: the pick.
//
// Returns:
//   - error: the failed writes, or nil.
func savePick(ctx context.Context, store settingsview.Setter, pick theme.Pick) error {
	_, themeErr := store.Set(ctx, themeSetting, []string{pick.Name})
	_, modeErr := store.Set(ctx, appearanceSetting, []string{pick.Mode})

	err := errors.Join(themeErr, modeErr)
	if err != nil {
		return fmt.Errorf("keep theme: %w", err)
	}

	return nil
}

// settingsTyping hands the key presses and pastes to the Settings view while one of its text
// settings is edited in its field, so the keys type into it rather than act. ctrl+c still quits.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the write enter starts, or nil.
//   - bool: whether the field took the message.
func (m *Model) settingsTyping(msg tea.Msg) (tea.Cmd, bool) {
	if m.view.settings == nil || !m.view.settings.Typing() {
		return nil, false
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.view.settings.Type(msg.String(), msg.Text)
	case tea.PasteMsg:
		return nil, m.view.settings.Paste(msg.Content)
	default:
		return nil, false
	}
}
