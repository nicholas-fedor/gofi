// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// openSignIn opens the dialog that signs in to a source again, by the source's kind: Link Plex
// for Plex, Quick Connect for Jellyfin, the password for a Subsonic server, with its address and
// user filled in from the Sources view's cards, the Google code for YouTube, and SoundCloud's
// sign-in page for SoundCloud. A source the model has nothing to sign in with, or no longer
// lists, opens nothing.
//
// Parameters:
//   - key: the server's key.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
func (m *Model) openSignIn(key string) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	details := m.view.sources.Server(key)

	switch src.Kind {
	case accounts.KindPlex:
		return m.openAccountSignIn(accountdialog.Plex(), signinSource(&src, details))
	case accounts.KindJellyfin:
		return m.openAccountSignIn(accountdialog.Jellyfin(), signinSource(&src, details))
	case accounts.KindSubsonic:
		return m.openAccountSignIn(accountdialog.Subsonic(), signinSource(&src, details))
	case accounts.KindYouTube:
		return m.openYouTubeSignIn(&src)
	case accounts.KindSoundCloud:
		return m.openAccountSignIn(accountdialog.SoundCloud(), signinSource(&src, details))
	default:
		// No other kind of server signs in.
	}

	return nil
}

// signinSource returns a source as the dialogs that sign in to it again or edit it take it: its
// key and name, with the address and user its card shows.
//
// Parameters:
//   - src: the source.
//   - details: the source's address and user.
//
// Returns:
//   - *signin.Source: the source.
func signinSource(src *source.Connection, details sourcesview.Server) *signin.Source {
	return &signin.Source{Key: src.Key, Name: src.Name, URL: details.URL, User: details.User}
}
