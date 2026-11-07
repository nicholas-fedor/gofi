// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

// openEdit opens what the Edit button of a source's card opens. For the local files, that is the
// Settings view's Library section, where the music folders live. Some sources open their Edit
// dialog at once. Their edit keeps every credential, such as SoundCloud's rename, or reaches the
// secrets store only for a sign-in its form offers, such as YouTube's. Any other source opens its
// Edit dialog once the secrets store its credentials live in is open.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command the Settings view or the dialog starts as it opens, or nil.
func (m *Model) openEdit(key string) tea.Cmd {
	src, ok := m.lineup.ByKey(key)

	switch {
	case !ok:
		return nil
	case src.Key == source.LocalKey:
		return m.openLibrarySettings()
	default:
		// The account dialog's kinds open below.
	}

	kind, ok := accountdialog.Named(src.Kind)
	if ok && !kind.EditOpensStore() {
		return m.openAccountEdit(kind, signinSource(&src, m.view.sources.Server(key)))
	}

	return tuiview.Ask(tuiview.SecretsMsg{Then: accountEditMsg{key: key}, Err: nil})
}

// openEditFlow opens the Edit dialog of a source by its kind, once the secrets store is open. It is
// the account dialog of a kind whose edit opens the store first. The address and user are filled in
// from the Sources view's cards. A source the model has nothing to edit with, or no longer lists,
// opens nothing.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
func (m *Model) openEditFlow(key string) tea.Cmd {
	src, ok := m.lineup.ByKey(key)
	if !ok {
		return nil
	}

	kind, ok := accountdialog.Named(src.Kind)
	if !ok || !kind.EditOpensStore() {
		return nil
	}

	return m.openAccountEdit(kind, signinSource(&src, m.view.sources.Server(key)))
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
