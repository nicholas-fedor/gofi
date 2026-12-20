// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Sections of the Settings view, in the order the list shows them, from 0.
const (
	// sectionPlayback is the sample rate, the output and ReplayGain.
	sectionPlayback section = iota
	// sectionLibrary is the music folders and their upkeep.
	sectionLibrary
	// sectionAppearance is the theme and the appearance.
	sectionAppearance
	// sectionSources is which sources a search asks.
	sectionSources
	// sectionScrobbling is ListenBrainz, Last.fm and the music servers.
	sectionScrobbling
	// sectionDesktop is the desktop notifications.
	sectionDesktop
	// sectionAdvanced is the mouse, cover art, the secrets store, the first run and gofi's
	// directories.
	sectionAdvanced
	// sectionLog is this run's log.
	sectionLog
	// sectionCount is how many sections there are.
	sectionCount
)

// OpenSection shows a section with the focus on its controls, as the Local card's Edit button
// asks for the Library section.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) OpenSection(section view.SettingsSection) tea.Cmd {
	switch section {
	case view.SettingsScrobbling:
		return s.enterSection(sectionScrobbling)
	case view.SettingsLibrary:
		return s.enterSection(sectionLibrary)
	default:
		return s.enterSection(sectionLibrary)
	}
}

// OpenLog shows the Log section with the focus on it and the cursor on the newest entry of a
// failure, as the log key and a click on a failure's toast ask.
//
// Parameters:
//   - failure: the failure's text, as the log has it, or "" for the newest entry.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) OpenLog(failure string) tea.Cmd {
	cmd := s.enterSection(sectionLog)
	s.logs.ShowFailure(failure)

	return cmd
}

// Resize fits the theme list and the log's entries to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: nil, as fitting reads nothing.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.appearance.Resize(area)
	s.logs.Resize(area)

	return nil
}

// crumb returns the name of the section the list's cursor is on, for the breadcrumb.
//
// Returns:
//   - string: the name, such as Playback.
func (s *State) crumb() string {
	return sectionNames()[s.section]
}

// enterSection shows a section and moves the focus to its controls, as enter does on it in the
// section list. The controls are the theme list of the Appearance section and the cursor's line
// of the others.
//
// Parameters:
//   - at: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) enterSection(at section) tea.Cmd {
	cmd := s.showSection(at)

	s.listFocus = false
	if at == sectionAppearance {
		s.appearance.FocusThemes()
	}

	if at == sectionLog {
		s.logs.Read()
	}

	return cmd
}

// showSection shows a section at the right.
//
// The Scrobbling section reads how the services are linked each time it shows, the Desktop
// section reads what it shows the first time, and the Log section reads the entries logged since
// it last showed.
//
// Parameters:
//   - at: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) showSection(at section) tea.Cmd {
	if at == s.section {
		return nil
	}

	s.section, s.button = at, 0

	switch at {
	case sectionScrobbling:
		return s.scrobbling.LoadLinks()
	case sectionDesktop:
		return s.desktop.Show()
	case sectionLog:
		s.logs.Read()

		return nil
	case sectionPlayback, sectionLibrary, sectionAppearance, sectionSources, sectionAdvanced, sectionCount:
		return nil
	default:
		return nil
	}
}
