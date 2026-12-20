// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// libraryRescannedMsg delivers the outcome of the Library section's Rescan now.
type libraryRescannedMsg struct {
	// err is the failure, or nil.
	err error
}

// CloseSettings closes the Settings view, putting back the theme it previews when the preview
// was not kept.
func (c *Cover) CloseSettings() {
	if c.settings == nil {
		return
	}

	c.settings.Appearance().Revert()

	c.settings = nil
}

// OpenSettingsOn opens the Settings view on a section, with the focus on its controls, as the
// Local card's Edit button does for the Library section.
//
// Parameters:
//   - section: the section.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the read of the settings and what the section reads as it shows.
func (c *Cover) OpenSettingsOn(section view.SettingsSection, width, height int) tea.Cmd {
	c.nowPlaying.Close()

	cmd := c.openSettings(width, height)

	return tea.Batch(cmd, c.settings.OpenSection(section))
}

// OpenLog opens the Settings view on its Log section, with the cursor on the newest entry of a
// failure, as the log key and a click on a failure's toast do. A Settings view that shows stays
// as it is but for the section.
//
// Parameters:
//   - failure: the failure's text, as the log has it, or "" for the newest entry.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the read of the settings when the view opens, or nil.
func (c *Cover) OpenLog(failure string, width, height int) tea.Cmd {
	var opened tea.Cmd

	if c.settings == nil {
		c.nowPlaying.Close()

		opened = c.openSettings(width, height)
	}

	return tea.Batch(opened, c.settings.OpenLog(failure))
}

// SettingsMsg takes in the messages of the Settings view: what its sections ask of the TUI, the
// outcome of the rescan they asked for, and the view's own reads and writes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Settings view's.
func (c *Cover) SettingsMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pane.ActionMsg:
		return c.settingsAct(&msg), true
	case libraryRescannedMsg:
		if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
			c.log.Warn().Err(msg.err).Msg("could not scan the music folders")
		}

		return nil, true
	default:
		return c.settingsLanded(msg)
	}
}

// ToggleSettings closes the Settings view while it shows, and otherwise opens it in place of the
// open view, the search or the Now playing view.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil.
func (c *Cover) ToggleSettings(width, height int) tea.Cmd {
	if c.settings != nil {
		c.CloseSettings()

		return nil
	}

	c.LeaveSearch()
	c.nowPlaying.Close()

	return c.openSettings(width, height)
}

// openSettings opens the Settings view on the theme settings in use, with its theme list fitted to
// the main panel.
//
// It reads the settings its other sections show. A TUI without a settings store keeps what is
// picked there for the session only.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the read of the settings, or nil without a store.
func (c *Cover) openSettings(width, height int) tea.Cmd {
	c.settings = c.newSettings()
	c.settings.Resize(layout.MainPanel(width, height))

	return c.settings.Open()
}

// settingsLanded takes in what the Settings view read and wrote and the desktop check it ran.
//
// It also takes in a change of the scrobble links, which the view reads again. The view's failures
// are logged whether it still shows or not. Each message is passed to the view while it shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read of the links, the read after a failed change, or nil.
//   - bool: whether the message was the Settings view's.
func (c *Cover) settingsLanded(msg tea.Msg) (tea.Cmd, bool) {
	switch msg.(type) {
	case ask.ScrobbleChangedMsg, ask.LinkedMsg:
		// The view reads the links again while it shows.
	default:
		if !c.settingsNoted(msg, c.log) {
			return nil, false
		}
	}

	if c.settings == nil {
		return nil, true
	}

	cmd, _ := c.settings.Update(msg)

	return cmd, true
}

// settingsAct opens the Sources view or scans the music folders, as a section asked.
//
// The dialog specs handle the section actions that open a dialog, such as showing the first run
// again.
//
// Parameters:
//   - msg: the action.
//
// Returns:
//   - tea.Cmd: the command the action starts, or nil.
func (c *Cover) settingsAct(msg *pane.ActionMsg) tea.Cmd {
	switch msg.Act {
	case pane.ActionOpenSources:
		c.CloseSettings()

		return c.tabs.Open(view.TabSources)
	case pane.ActionRescan:
		return c.rescanLibrary()
	default:
		// Every action is listed above.
	}

	return nil
}

// rescanLibrary scans the music folders through the running gofi's scanner.
//
// The scanner tells the Local card how far it has come. It lists the local files again once it
// changed the index.
//
// Returns:
//   - tea.Cmd: the scan, which delivers a libraryRescannedMsg, or nil when the TUI has nothing to
//     scan with.
func (c *Cover) rescanLibrary() tea.Cmd {
	scanner := c.scanner
	if scanner == nil {
		return nil
	}

	return c.run(func(ctx context.Context) tea.Msg {
		_, err := scanner.ScanLibrary(ctx, nil)

		return libraryRescannedMsg{err: err}
	})
}
