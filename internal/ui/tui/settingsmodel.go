// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// settingsAct names what a section asks of the model, beyond a change of a setting.
type settingsAct int

// settingsActionMsg asks the model to do what a section's button or row stands for.
type settingsActionMsg struct {
	// arg is the folder or the service the action is for, or "".
	arg string
	// act is the action.
	act settingsAct
}

// scrobbleChangedMsg tells the Settings view that a scrobbling service was linked or unlinked,
// so it reads the links again.
type scrobbleChangedMsg struct{}

// libraryRescannedMsg delivers the outcome of the Library section's Rescan now.
type libraryRescannedMsg struct {
	// err is the failure, or nil.
	err error
}

// SettingsHooks are what the Settings view reaches beyond the settings themselves. Each is nil,
// or the zero value, for a model that has none, whose rows then show or do nothing.
type SettingsHooks struct {
	// Scanner scans the music folders for Rescan now.
	Scanner LibraryScanner
	// Scrobble links and unlinks ListenBrainz and Last.fm, and reads how they are linked.
	Scrobble ScrobbleLinker
	// Desktop checks the desktop's notification service, as gofi doctor does.
	Desktop doctor.DesktopProbe
	// Dirs are gofi's directories.
	Dirs dirs.Dirs
}

// LibraryScanner scans the music folders of the running gofi, as gofi library scan does over
// the socket, and tells the TUI how far the scan has come. Its calls run outside the update
// loop.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders unless a scan runs already.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (local.Result, error)
}

// What a section asks of the model.
const (
	// actionOpenSources opens the Sources view.
	actionOpenSources settingsAct = iota + 1
	// actionWelcome shows the first run again.
	actionWelcome
	// actionAddFolder opens the Add folder dialog.
	actionAddFolder
	// actionRemoveFolder asks before a music folder is removed.
	actionRemoveFolder
	// actionRescan scans the music folders.
	actionRescan
	// actionLink opens a scrobbling service's link dialog.
	actionLink
	// actionUnlink asks before a scrobbling service is unlinked.
	actionUnlink
)

// The running gofi's keeper scans the music folders for the Settings view.
var _ LibraryScanner = (*instanceKeeper)(nil)

// settingsAction returns the command that asks the model for an action.
//
// Parameters:
//   - act: the action.
//   - arg: the folder or the service the action is for, or "".
//
// Returns:
//   - tea.Cmd: the command, which delivers a settingsActionMsg.
func settingsAction(act settingsAct, arg string) tea.Cmd {
	return func() tea.Msg { return settingsActionMsg{arg: arg, act: act} }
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

// settingsAct does what a section asked: open the Sources view, show the first run again,
// open a dialog over the view, or scan the music folders. A dialog that keeps credentials or
// removes them opens once the secrets store is open.
//
// Parameters:
//   - msg: the action.
//
// Returns:
//   - tea.Cmd: the command the action starts, or nil.
func (m *Model) settingsAct(msg *settingsActionMsg) tea.Cmd {
	switch msg.act {
	case actionOpenSources:
		m.closeSettings()

		return m.openTab(tabSources)
	case actionWelcome:
		return m.welcomeAgain()
	case actionAddFolder:
		m.openFolderDialog()
	case actionRemoveFolder:
		m.openRemoveFolder(msg.arg)
	case actionRescan:
		return m.rescanLibrary()
	case actionLink:
		return m.withSecrets(serverFlow{form: nil, key: msg.arg, kind: flowScrobbleLink})
	case actionUnlink:
		return m.withSecrets(serverFlow{form: nil, key: msg.arg, kind: flowScrobbleUnlink})
	default:
		// Every action is listed above.
	}

	return nil
}

// settingsLanded takes in how the scrobbling services are linked, a change of their links,
// which reads them again, and the desktop check, while the Settings view shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read of the links, or nil.
//   - bool: whether the message was the Settings view's.
func (m *Model) settingsLanded(msg tea.Msg) (tea.Cmd, bool) {
	state := m.view.settings

	switch msg := msg.(type) {
	case scrobbleLinksMsg:
		m.warn(msg.err, "could not read the scrobble links")

		if state != nil && msg.err == nil {
			state.links = msg.statuses
		}
	case scrobbleChangedMsg, signin.LinkedMsg:
		if state != nil {
			return state.loadLinks(), true
		}
	case desktopCheckedMsg:
		if state != nil {
			state.desktop.check, state.desktop.done = msg.check, true
		}
	default:
		return nil, false
	}

	return nil, true
}

// settingsMsg takes in the messages of the Settings view: the settings it read and wrote, the
// links and the desktop check it read, and what its sections ask of the model. The reads land
// in the view while it shows, and are dropped once it closed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Settings view's.
func (m *Model) settingsMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case settingsActionMsg:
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
		return m.settingsRead(msg)
	}
}

// settingsRead takes in the settings the Settings view read and the outcome of its changes,
// whose failures are logged. A failed change reads the settings again, so the view shows what
// they hold.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read that follows a failed change, or nil.
//   - bool: whether the message was the Settings view's.
func (m *Model) settingsRead(msg tea.Msg) (tea.Cmd, bool) {
	state := m.view.settings

	switch msg := msg.(type) {
	case settingsReadMsg:
		m.warn(msg.err, "could not read the settings")

		if state != nil {
			state.landValues(&msg)
		}
	case settingWrittenMsg:
		m.warn(msg.err, "could not change the setting")

		if state != nil {
			return state.landWritten(&msg), true
		}
	default:
		return m.settingsLanded(msg)
	}

	return nil, true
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
		write = m.view.settings.write(firstRunSetting, textTrue)
	}

	m.closeSettings()

	m.opts.Welcome = true
	m.openWelcome(m.ctx)

	return tea.Batch(write, m.countWelcome())
}
