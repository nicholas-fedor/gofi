// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// landEdit takes in the outcome of saving a server's edit, as a sign-in again is taken in. The
// server's new connection takes the old one's place in the sources, among them by its new name. It
// is tested at once, so its card shows whether it works. The cursor stays on its card. A failed
// edit is logged, unless its dialog stopped it as it closed. The dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the server and list the sources again, or nil when the
//     edit failed.
func (m *Model) landEdit(msg *signin.SourceEditedMsg) tea.Cmd {
	if msg.Err != nil {
		m.warnFailed(msg.Err, "could not edit the source")

		return nil
	}

	src := msg.Conn

	return m.replaceSource(&src)
}

// landRename takes in the outcome of renaming a source. The source takes its new name in the
// sources and its place among them by it. The cursor stays on its card. A failed rename is logged,
// and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources again, or nil when the
//     rename failed or the source is gone.
func (m *Model) landRename(msg *signin.SourceRenamedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not rename the source")

		return nil
	}

	src, ok := m.lineup.ByKey(msg.Key)
	if !ok {
		return nil
	}

	src.Name = msg.Account.DisplayName()

	return m.replaceSource(&src)
}

// openLibrarySettings opens the Settings view on its Library section, with the focus on its
// controls, as the Local card's Edit button does.
//
// Returns:
//   - tea.Cmd: the read of the settings and what the section reads as it shows.
func (m *Model) openLibrarySettings() tea.Cmd {
	m.view.nowPlaying.Close()

	cmd := m.openSettings()

	return tea.Batch(cmd, m.view.settings.OpenSection(settingsview.SectionLibrary))
}
