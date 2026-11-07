// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
)

// Every view the TUI runs as a part takes keys, messages and the pointer through the view
// contract.
var (
	_ panel.View = (*artists.State)(nil)
	_ panel.View = (*albumsview.State)(nil)
	_ panel.View = (*tracks.State)(nil)
	_ panel.View = (*playlistsview.State)(nil)
	_ panel.View = (*queue.State)(nil)
	_ panel.View = (*radio.State)(nil)
	_ panel.View = (*sourcesview.State)(nil)
	_ panel.View = (*searchview.State)(nil)
	_ panel.View = (*settingsview.State)(nil)
	_ panel.View = (*nowplaying.State)(nil)
)

// pointers returns the views the pointer acts on, in the order a click, a double-click or a step of
// the wheel is offered to them. The open tab's part comes first, alone of the parts, since the
// parts share zone types such as the source picker's. The order matters where two views draw
// zones of one type, such as the cards of the Albums and Playlists views. A view that takes such
// a zone only while it shows comes after the one that always takes it.
//
// Returns:
//   - []panel.Pointer: the views.
func (m *Model) pointers() []panel.Pointer {
	var part []panel.Pointer

	if open := m.view.spec(m.view.tab).part; open != nil {
		part = append(part, open)
	}

	if m.view.nowPlaying.Showing() {
		part = append(part, m.view.nowPlaying)
	}

	part = append(part, m.view.search)

	if m.view.settings != nil {
		part = append(part, m.view.settings)
	}

	return part
}
