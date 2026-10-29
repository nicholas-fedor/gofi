// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// landEdit takes in the outcome of saving a server's edit, as a sign-in again is taken in: the
// server's new connection takes the old one's place in the sources, among them by its new name,
// and is tested at once, so its card shows whether it works, with the cursor kept on its card. A
// failed edit is logged, and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the server and list the sources again, or nil when the
//     edit failed.
func (m *Model) landEdit(msg *signin.SourceEditedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not edit the source")

		return nil
	}

	src := msg.Conn

	return m.replaceSource(&src)
}

// landRename takes in the outcome of renaming a source: the source takes its new name in the
// sources, among them by it, with the cursor kept on its card. A failed rename is logged, and its
// dialog says why.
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

	src, ok := m.lineup.byKey(msg.Key)
	if !ok {
		return nil
	}

	src.Name = msg.Account.DisplayName()

	return m.replaceSource(&src)
}

// openEdit opens what the Edit button of a source's card opens: the Settings view's Library
// section for the local files, where the music folders live, the Edit dialog of a YouTube source
// at once, since only its Google account keeps credentials, the Edit dialog of a SoundCloud
// source at once, since it renames the source alone, and the Edit dialog of a server once the
// secrets store its credentials live in is open.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command the Settings view or the dialog starts as it opens, or nil.
func (m *Model) openEdit(key string) tea.Cmd {
	src, ok := m.lineup.byKey(key)

	switch {
	case !ok:
		return nil
	case src.Key == source.LocalKey:
		return m.openLibrarySettings()
	case src.Kind == accounts.KindYouTube:
		return m.openYouTubeEdit(&src)
	case src.Kind == accounts.KindSoundCloud:
		m.openAccountEdit(accountdialog.SoundCloud(), signinSource(&src, m.view.sources.Server(key)))

		return nil
	default:
		return m.withSecrets(serverFlow{form: nil, key: key, kind: flowEdit})
	}
}

// openEditFlow opens the Edit dialog of a source by its kind, once the secrets store is open:
// the Subsonic and Jellyfin dialogs with the server's address and user filled in from the
// Sources view's cards, the Plex dialog, and the YouTube dialog. A source the model has nothing
// to edit with, or no longer lists, opens nothing.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
func (m *Model) openEditFlow(key string) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	if src.Kind == accounts.KindYouTube {
		return m.openYouTubeEdit(&src)
	}

	details := m.view.sources.Server(key)

	switch src.Kind {
	case accounts.KindSubsonic:
		m.openAccountEdit(accountdialog.Subsonic(), signinSource(&src, details))
	case accounts.KindJellyfin:
		m.openAccountEdit(accountdialog.Jellyfin(), signinSource(&src, details))
	case accounts.KindPlex:
		m.openAccountEdit(accountdialog.Plex(), signinSource(&src, details))
	default:
		// No other kind of server is edited.
	}

	return nil
}

// openLibrarySettings opens the Settings view on its Library section, with the focus on its
// controls, as the Local card's Edit button does.
//
// Returns:
//   - tea.Cmd: the read of the settings and what the section reads as it shows.
func (m *Model) openLibrarySettings() tea.Cmd {
	m.view.nowPlaying.Open = false

	cmd := m.openSettings()

	return tea.Batch(cmd, m.view.settings.OpenSection(settingsview.SectionLibrary))
}
