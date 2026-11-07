// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// Crumb returns the name of the section the list's cursor is on, for the breadcrumb.
//
// Returns:
//   - string: the name, such as Playback.
func (s *State) Crumb() string {
	return sectionNames()[s.section]
}

// Current returns the theme under the cursor of the theme list.
//
// Returns:
//   - *theme.Theme: the theme.
//   - bool: false when the list is empty.
func (s *State) Current() (*theme.Theme, bool) {
	if s.list.Cursor >= len(s.choices) {
		return nil, false
	}

	return s.choices[s.list.Cursor].theme, true
}

// Folders returns the music folders the Library section shows.
//
// Returns:
//   - []string: the folders, in their order.
func (s *State) Folders() []string {
	return s.values.folders()
}

// Link returns how a service is linked, as [scrobble.StatusOf] reads it from the links the view
// read and the scrobbler's latest report.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - scrobble.Status: whether the service is linked or refused the sign-in, its account, or ""
//     while it is not known, and how many plays wait for it.
func (s *State) Link(service string) scrobble.Status {
	var reports []scrobble.ServiceReport

	if s.deps.Scrobble != nil {
		reports = s.deps.Scrobble.Report().Services
	}

	return scrobble.StatusOf(service, s.links, reports)
}
