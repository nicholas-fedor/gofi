// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// pointerFuncs is a part the pointer acts on through the model's own functions, for a view that
// takes the pointer only while it shows, such as Browse or the album detail.
type pointerFuncs struct {
	// click acts on a click.
	click func(tag any) (tea.Cmd, bool)
	// doubleClick acts on a double-click.
	doubleClick func(tag any) (tea.Cmd, bool)
	// scroll acts on a step of the wheel.
	scroll func(tag any, key string) (tea.Cmd, bool)
}

// The tab views take keys and the pointer. The search view and the parts take the pointer alone.
var (
	_ tuiview.Pointer = (*artists.State)(nil)
	_ tuiview.Pointer = (*albumsview.State)(nil)
	_ tuiview.Pointer = (*tracks.State)(nil)
	_ tuiview.Pointer = (*playlistsview.State)(nil)
	_ tuiview.View    = (*queue.State)(nil)
	_ tuiview.Pointer = (*radio.State)(nil)
	_ tuiview.Pointer = (*sourcesview.State)(nil)
	_ tuiview.Pointer = (*searchview.State)(nil)
	_ tuiview.Pointer = pointerFuncs{click: nil, doubleClick: nil, scroll: nil}
)

// Click acts on a click.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the part's.
func (p pointerFuncs) Click(tag any) (tea.Cmd, bool) {
	return p.click(tag)
}

// DoubleClick acts on a double-click.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the part opens.
func (p pointerFuncs) DoubleClick(tag any) (tea.Cmd, bool) {
	return p.doubleClick(tag)
}

// Scroll acts on a step of the wheel.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the part scrolls.
func (p pointerFuncs) Scroll(tag any, key string) (tea.Cmd, bool) {
	return p.scroll(tag, key)
}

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

	return append(part,
		m.view.search, m.view.radio,
		pointerFuncs{click: m.browseClick, doubleClick: m.browseDoubleClick, scroll: m.browseScroll},
		m.view.sources,
		pointerFuncs{click: m.settingsClick, doubleClick: m.settingsDoubleClick, scroll: m.settingsScroll},
		m.view.albums,
		pointerFuncs{click: m.albumDetailClick, doubleClick: m.albumDetailDoubleClick, scroll: m.albumDetailScroll},
		pointerFuncs{click: m.playlistsClick, doubleClick: m.playlistsDoubleClick, scroll: m.playlistsScroll},
	)
}
