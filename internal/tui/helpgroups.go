// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// helpGroups returns the groups of keys the help overlay lists: the global table, with the tab
// keys, the grid key and the seek step the model binds, and the group of the open view.
//
// Parameters:
//   - vw: the TUI state, which names the open view.
//
// Returns:
//   - []keymap.Group: the groups, from the left of the overlay.
func helpGroups(vw *view) []keymap.Group {
	views := panelview.AllTabs()
	viewKeys := make([]string, 0, len(views))

	for _, each := range views {
		viewKeys = append(viewKeys, each.Key())
	}

	groups := help.Groups(&help.Bindings{Views: viewKeys, Grid: keymap.ViewToggle, Seek: transport.SeekStep})

	return append(groups, vw.panel.Cover().Help()...)
}
