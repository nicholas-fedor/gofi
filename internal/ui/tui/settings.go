// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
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

// openSettings opens the Settings view on the theme settings in use, with its theme list fitted to
// the main panel. It reads the settings its other sections show. A model without a settings store
// keeps what is picked there for the session only.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil without a store.
func (m *Model) openSettings() tea.Cmd {
	deps := settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: m.view.sources, Scrobble: &m.view.scrobble,
		Probe: m.opts.Hooks.Desktop, Terminals: m.opts.Hooks.Terminals, Platform: m.opts.Hooks.Platform,
		Exporter: nil, KeepPick: nil,
		ServiceName: scrobbleName, Apply: m.applyTheme,
		Dirs: m.opts.Hooks.Dirs, LogLevel: m.opts.Log.GetLevel().String(), Output: m.view.nowPlaying.Output,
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

	m.view.settings = settingsview.New(m.viewRuntime(), &deps)
	m.view.settings.Resize(mainPanelRect(m.width, m.height))

	return m.view.settings.Open()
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

// settingsMsg takes in the messages of the Settings view: what its sections ask of the model,
// the outcome of the rescan they asked for, and the view's own reads and writes.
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
	case libraryRescannedMsg:
		if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
			m.log.Warn().Err(msg.err).Msg("could not scan the music folders")
		}

		return nil, true
	default:
		return m.settingsLanded(msg)
	}
}

// settingsLanded takes in what the Settings view read and wrote and the desktop check it ran. It
// also takes in a change of the scrobble links, which reads them again. Their failures are logged
// whether the view still shows or not. They land in the view while it shows.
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

// settingsAct does what a section asked that opens no dialog: it opens the Sources view, shows
// the first run again or scans the music folders. The dialog specs open the rest.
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
	case settingsview.ActionRescan:
		return m.rescanLibrary()
	default:
		// Every action is listed above.
	}

	return nil
}

// rescanLibrary scans the music folders through the running gofi's scanner. The scanner tells the
// Local card how far it has come. It lists the local files again once it changed the index.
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
		write = m.view.settings.Write(settings.FirstRunKey, "true")
	}

	m.closeSettings()

	m.opts.Welcome = true
	m.openWelcome(m.ctx)

	return tea.Batch(write, m.countWelcome())
}

// landThemeExported reports an export in a toast. An info toast shows the file's path, with the
// home directory as ~/, cut from its start so the file's name shows. An error toast points at the
// log, which holds the failure.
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

	body := canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth)

	return m.view.toasts.Push(toast.Info, toastExportedTitle+msg.Name, body)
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
	_, themeErr := store.Set(ctx, settings.ThemeKey, []string{pick.Name})
	_, modeErr := store.Set(ctx, settings.AppearanceKey, []string{pick.Mode})

	err := errors.Join(themeErr, modeErr)
	if err != nil {
		return fmt.Errorf("keep theme: %w", err)
	}

	return nil
}

// openLibrarySettings opens the Settings view on its Library section, with the focus on its
// controls, as the Local card's Edit button does.
//
// Returns:
//   - tea.Cmd: the read of the settings and what the section reads as it shows.
func (m *Model) openLibrarySettings() tea.Cmd {
	m.view.nowPlaying.Close()

	cmd := m.openSettings()

	return tea.Batch(cmd, m.view.settings.OpenSection(settingsview.SectionLibrary))
}
