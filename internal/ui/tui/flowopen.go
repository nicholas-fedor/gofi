// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// openAddSource opens the Add Navidrome / Subsonic dialog, the add source flow, unless the
// model has nothing to add servers with.
func (m *Model) openAddSource() {
	if m.opts.Adder == nil {
		return
	}

	m.openDialog(newSubsonicDialog(m.opts.Adder, m.run))
}

// openJellyfin opens the Add Jellyfin dialog, unless the model has nothing to add Jellyfin
// servers with.
func (m *Model) openJellyfin() {
	if m.opts.Jellyfin == nil {
		return
	}

	m.openDialog(newJellyfinDialog(&jellyfinDeps{
		parent: m.ctx, adder: m.opts.Jellyfin, run: m.run, src: nil, details: serverDetails{url: "", user: ""},
	}))
}

// openPlex opens the Link Plex dialog, which asks plex.tv for a code as it opens, unless the
// model has nothing to link Plex servers with.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil.
func (m *Model) openPlex() tea.Cmd {
	return m.openPlexLink("")
}

// openPlexLink opens the Link Plex dialog for a new server, or for the source with key.
//
// Parameters:
//   - relink: the key of the source to link again, or "" for a new server.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil when the model has nothing to link with.
func (m *Model) openPlexLink(relink string) tea.Cmd {
	if m.opts.Plex == nil {
		return nil
	}

	dialog := newPlexDialog(m.ctx, m.opts.Plex, m.run, m.view.now, relink)
	if !m.openDialog(dialog) {
		return nil
	}

	return dialog.start()
}

// openSignIn opens the dialog that signs in to a source again, by the source's kind: Link Plex
// for Plex, Quick Connect for Jellyfin, the password for a Subsonic server, with its address and
// user filled in from the Sources view's cards, the Google code for YouTube, and SoundCloud's
// sign-in page for SoundCloud. A source the
// model has nothing to sign in with, or no longer lists, opens nothing.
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

	details := m.view.sources.details.servers[key]

	switch src.Kind {
	case remote.KindPlex:
		return m.openPlexLink(key)
	case remote.KindJellyfin:
		if m.opts.Jellyfin != nil {
			m.openDialog(newJellyfinDialog(&jellyfinDeps{
				parent: m.ctx, adder: m.opts.Jellyfin, run: m.run, src: &src, details: details,
			}))
		}
	case remote.KindSubsonic:
		if m.opts.Adder != nil {
			m.openDialog(newSubsonicSignIn(m.opts.Adder, m.run, &src, details))
		}
	case accounts.KindYouTube:
		return m.openYouTubeSignIn(&src)
	case accounts.KindSoundCloud:
		return m.openSoundCloudSignIn(&src)
	default:
		// No other kind of server signs in.
	}

	return nil
}
