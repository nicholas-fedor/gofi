// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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

// Link returns how a service is linked. It reads the links the view read, with the plays the
// scrobbler's latest report counts. Before the links are read, it reads the report alone.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - bool: whether the service is linked.
//   - string: the account, or "" while it is not known.
//   - int: how many plays wait for the service.
func (s *State) Link(service string) (bool, string, int) {
	var reports []scrobble.ServiceReport

	if s.deps.Scrobble != nil {
		reports = s.deps.Scrobble.Report().Services
	}

	status := scrobble.StatusOf(service, s.links, reports)

	return status.Linked, status.User, status.Queued
}
