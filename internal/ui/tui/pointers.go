// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// Every view the TUI runs as a part takes keys, messages and the pointer through the view
// contract.
var (
	_ tuiview.View = (*artists.State)(nil)
	_ tuiview.View = (*albumsview.State)(nil)
	_ tuiview.View = (*tracks.State)(nil)
	_ tuiview.View = (*playlistsview.State)(nil)
	_ tuiview.View = (*queue.State)(nil)
	_ tuiview.View = (*radio.State)(nil)
	_ tuiview.View = (*sourcesview.State)(nil)
	_ tuiview.View = (*searchview.State)(nil)
	_ tuiview.View = (*settingsview.State)(nil)
	_ tuiview.View = (*nowplaying.State)(nil)
)

// pointers returns the views the pointer acts on, in the order a click, a double-click or a step of
// the wheel is offered to them. The open tab's part comes first, alone of the parts, since the
// parts share zone types such as the source picker's. The order matters where two views draw
// zones of one type, such as the cards of the Albums and Playlists views. A view that takes such
// a zone only while it shows comes after the one that always takes it.
//
// Returns:
//   - []tuiview.Pointer: the views.
func (m *Model) pointers() []tuiview.Pointer {
	var part []tuiview.Pointer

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
