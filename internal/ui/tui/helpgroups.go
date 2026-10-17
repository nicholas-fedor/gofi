// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
)

// helpGroups returns the groups of keys the help overlay lists: the global table, with the tab
// keys, the grid key and the seek step the model binds, and the group of the open view.
//
// Parameters:
//   - vw: the TUI state, which names the open view.
//
// Returns:
//   - []help.Group: the groups, from the left of the overlay.
func helpGroups(vw *view) []help.Group {
	views := tabs()
	viewKeys := make([]string, 0, len(views))

	for _, each := range views {
		viewKeys = append(viewKeys, each.key())
	}

	groups := help.Groups(&help.Bindings{Views: viewKeys, Grid: viewToggleKey, Seek: seekStep})

	return append(groups, viewHelp(vw)...)
}

// viewHelp returns the group of keys named after the open view, for a view with keys of its own
// that the help names: SOURCES on the Sources view. The Settings, Now playing and Search views
// cover the view under them, so they show none.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []help.Group: the group, or none.
func viewHelp(vw *view) []help.Group {
	if vw.tab != tabSources || vw.settings != nil || vw.nowPlaying.Open || vw.searching {
		return nil
	}

	return []help.Group{{Title: "SOURCES", Entries: []help.Entry{
		{Caps: addSourceKey, Text: "add", Keys: []string{addSourceKey}},
		{Caps: editSourceKey, Text: "edit", Keys: []string{editSourceKey}},
		{Caps: testSourceKey, Text: "test", Keys: []string{testSourceKey}},
		{Caps: inSearchKey, Text: "in search", Keys: []string{inSearchKey}},
		{Caps: removeSourceKey, Text: "remove", Keys: []string{removeSourceKey}},
	}}}
}
