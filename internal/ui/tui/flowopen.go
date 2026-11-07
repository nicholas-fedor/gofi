// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// openAddMenu opens the add source menu over the Sources view, with the cursor on its first kind.
// The Sources view opens first when another view shows, as its key opens it. The main panel takes
// the focus, as it does for every menu. The compact and full layouts alone draw it.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (m *Model) openAddMenu() tea.Cmd {
	if !layout.Browses(layout.For(m.width, m.height)) {
		return nil
	}

	cmd := m.goTo(tabSources)

	m.view.closeMenus()

	m.view.focus = focusMain
	m.view.sources.OpenMenu()

	return cmd
}
