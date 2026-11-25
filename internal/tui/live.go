// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// liveMsg handles what changes while the TUI runs without the TUI asking for it:
//   - the settings after a change.
//   - the themes directory read again for a theme the TUI did not know.
//   - the radio stations after a gofi radio command changed them.
//   - gofi's own playlists after a gofi playlist command changed them.
//   - the favorites and the plays after a command or a play changed them.
//   - the scans and the watch of the music folders.
//   - a source a gofi source command put in search or took out, which the Sources view shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the change starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) liveMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.LocalSearchMsg:
		m.followLocalSearch(&msg)

		return nil, true
	case live.SettingsMsg:
		return m.settingsChanged(&msg), true
	case live.QuitsMsg:
		m.qQuits = msg.Quits

		return nil, true
	case ask.ListedMsg:
		return m.takeListing(&msg), true
	case live.SearchMsg:
		found := panelview.SourceSearchMsg{Err: nil, Key: msg.Key, On: msg.On}

		return m.view.tabs.Msg(panelview.TabSources, found), true
	case themesReadMsg:
		m.landThemes(&msg)

		return nil, true
	default:
		return nil, m.landLibrary(msg)
	}
}

// libraryChanged follows a change to one of gofi's own libraries, made through the TUI or by a
// command. After a change to the favorites, the views mark their rows again. Every part hears of
// the change, so the views that list the library list it again.
//
// Parameters:
//   - kind: the library that changed.
//
// Returns:
//   - tea.Cmd: the commands that list it again, or nil.
func (m *Model) libraryChanged(kind changes.Kind) tea.Cmd {
	if kind == changes.KindFavorites {
		m.view.marks.Changed()
	}

	return m.view.tabs.PartsAll(ask.ChangedMsg{Kind: kind})
}

// settingsChanged takes in the settings after a change. A theme or appearance other than the one
// the screen shows repaints the whole TUI at once. A theme the TUI does not know, such as one gofi
// theme import kept while the TUI runs, reads the themes directory again first. The pick is taken
// in once the themes are read. While the Settings view or the first run previews a theme, the new
// pick becomes the one it puts back, so the preview stays until the view closes. The Settings view,
// while it shows, reads the settings its sections show again. The Sources view, while it is the
// open tab, reads its details again, since they show the music folders.
//
// Parameters:
//   - msg: the settings after the change.
//
// Returns:
//   - tea.Cmd: the read of the themes directory, of the Settings view's settings and of the
//     Sources view's details, or nil.
func (m *Model) settingsChanged(msg *live.SettingsMsg) tea.Cmd {
	m.held = msg.Pick

	var read tea.Cmd

	if m.knowsTheme(msg.Pick.Name) || m.opts.ThemeFiles == nil {
		m.takePick(msg.Pick)
	} else {
		read = m.readThemes(msg.Pick)
	}

	if m.view.cover.Settings() != nil {
		read = tea.Batch(read, m.view.cover.Settings().Open())
	}

	if m.view.tabs.Current() == panelview.TabSources {
		return tea.Batch(read, m.view.sources.Open())
	}

	return read
}

// followLocalSearch puts the music folders in search or leaves them out as search.local says after
// a change of the settings. The search asks the new members from its next query, as after the
// Sources view's i, and the Local card shows the change. A lineup that has the music folders that
// way already stays as it is. That happens after i or gofi source search local, which also deliver
// the change.
//
// Parameters:
//   - msg: whether a search of every source asks the music folders.
func (m *Model) followLocalSearch(msg *ask.LocalSearchMsg) {
	src, ok := m.follower.ByKey(source.LocalKey)
	if !ok || src.InSearch == msg.On {
		return
	}

	m.follower.MarkInSearch(source.LocalKey, msg.On)
}

// takeListing lists the sources as the registry lists them now. A removed active source makes
// the first one active, and the views list it.
//
// Parameters:
//   - msg: the registry's listing.
//
// Returns:
//   - tea.Cmd: the listing of the new active source, or nil when the active source stays.
func (m *Model) takeListing(msg *ask.ListedMsg) tea.Cmd {
	return m.sourcesChanged(panelview.SourcesChangedMsg{Switched: m.lineup.Take(&msg.Listing)})
}

// takePick takes in the pick the settings hold. While the Settings view or the first run shows, it
// puts that pick back when it closes. Otherwise a pick other than the one the screen shows repaints
// the whole TUI.
//
// Parameters:
//   - pick: the theme and appearance the settings hold.
func (m *Model) takePick(pick theme.Pick) {
	switch {
	case m.view.cover.Settings() != nil:
		m.view.cover.Settings().Appearance().Stored(pick)
	case m.view.dialogs.BeneathOpen():
		// The first run reads the pick the settings hold as it skips.
	case pick != theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}:
		m.applyTheme(pick.Name, pick.Mode)
	default:
		// The screen shows the pick already.
	}
}

// landScan takes in a scan of the music folders: the first run's, the one gofi local scan asked
// for, or a rescan gofi started itself. A failed scan is logged. A scan that changed the index
// counts the local files again for the sidebar and their card. While they are the active source, it
// lists them again, with the cursor kept on its album where it can be.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the count and the commands for the local files' pages, or nil.
func (m *Model) landScan(msg *ask.ScannedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not scan the music folders")

		return nil
	}

	if !msg.Changed {
		return nil
	}

	return tea.Batch(m.countLocal(), m.relistLocal())
}
