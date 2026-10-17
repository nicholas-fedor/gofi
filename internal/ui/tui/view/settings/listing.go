// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"slices"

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

// Link returns how a service is linked: from the links the view read, with the plays the
// scrobbler's latest report counts, or from the report alone before the links are read.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - bool: whether the service is linked.
//   - string: the account, or "" while it is not known.
//   - int: how many plays wait for the service.
func (s *State) Link(service string) (bool, string, int) {
	linked, user, queued := false, "", 0

	var reports []scrobble.ServiceReport

	if s.deps.Scrobble != nil {
		reports = s.deps.Scrobble.Report().Services

		at := slices.IndexFunc(reports, func(each scrobble.ServiceReport) bool { return each.Service == service })
		if at >= 0 {
			linked, queued = reports[at].Linked, reports[at].Queued
		}
	}

	if at := slices.IndexFunc(s.links, func(each scrobble.Status) bool { return each.Service == service }); at >= 0 {
		linked, user = s.links[at].Linked, s.links[at].User

		if len(reports) == 0 {
			queued = s.links[at].Queued
		}
	}

	return linked, user, queued
}
