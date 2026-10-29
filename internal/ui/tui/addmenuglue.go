// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// openAddMenu opens the add source menu over the Sources view, with the cursor on its first
// kind. The Sources view opens first when another view shows, as its key opens it, and the main
// panel takes the focus, as it does for every menu. The compact and full layouts alone draw it.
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

// addMenuKey hands a key press to the open add source menu, and opens the flow of the kind it
// picks at once.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the flow starts, tea.Quit for a quit key, or nil.
func (m *Model) addMenuKey(key string) tea.Cmd {
	cmd, kind := m.view.sources.MenuKey(key)
	if kind == "" {
		return cmd
	}

	return m.openAddFlow(kind)
}

// openAddFlow opens the flow that adds a source of the kind the add source menu picked: a
// server's and SoundCloud's once the secrets store is open, and YouTube's at once, since only its
// Google account keeps credentials.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - tea.Cmd: the check of the secrets store, the command the flow starts, or nil for a kind no
//     flow adds.
func (m *Model) openAddFlow(kind string) tea.Cmd {
	if kind == accounts.KindYouTube {
		return m.openYouTube(youtube.ModeNone)
	}

	added, ok := accountdialog.Named(kind)
	if !ok {
		return nil
	}

	return m.withSecrets(addFlow(added))
}
