// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// register makes a view the part of a tab.
//
// Parameters:
//   - t: the tab.
//   - part: the tab's view.
func (vw *view) register(t tab, part tuiview.View) {
	for i := range vw.tabs {
		if vw.tabs[i].kind == t {
			vw.tabs[i].part = part
		}
	}
}

// registerParts builds the tabs' views that are parts, each over its tab's runtime, and makes
// each its tab's part: the Queue, the Albums, the Tracks, the Artists and the Playlists views. The
// Artists view lists one artist's albums in the order the Albums tab keeps for them. The Playlists
// view lists the sources that keep playlists, gofi's own lists first.
//
// Parameters:
//   - lists: gofi's own lists, which the Playlists view lists first, or nil while gofi keeps none.
func (m *Model) registerParts(lists *library.Lists) {
	// A nil library must reach the view as no lister at all.
	var builtins playlistsview.Builtins

	if lists != nil {
		builtins = lists
	}

	m.view.lists = playlistsview.New(m.runtime(tabPlaylists), playlistsview.Deps{
		Parent: m.ctx, Library: ownLibrary(&m.opts), Builtins: builtins, Sources: m.playlistSources, Run: m.run,
		Load: m.loadPlaylistItems, SourceName: func(key string) string { return sidebarName(m.view.lineup, key) },
	})

	m.view.queue = queue.New(m.runtime(tabQueue))
	m.view.albums = albumsview.New(m.runtime(tabAlbums))
	m.view.tracks = tracks.New(m.runtime(tabTracks))
	m.view.artists = artists.New(m.runtime(tabArtists), func() media.AlbumSort {
		return m.view.albums.ArtistOrder()
	})

	m.view.register(tabQueue, m.view.queue)
	m.view.register(tabAlbums, m.view.albums)
	m.view.register(tabTracks, m.view.tracks)
	m.view.register(tabArtists, m.view.artists)
	m.view.register(tabPlaylists, m.view.lists)
}

// menuPart returns the open tab's part while it shows a menu and no view shows in the tab's place.
//
// Returns:
//   - tuiview.View: the part, or nil when no part shows a menu.
func (vw *view) menuPart() tuiview.View { //nolint:ireturn // The parts are views of many types, held as view.View.
	part := vw.spec(vw.tab).part
	if part == nil || tabHidden(vw) || !part.Menu() {
		return nil
	}

	return part
}

// partsMsg offers a message to each tab's part in turn, until one takes it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the part that took it starts, or nil.
//   - bool: whether a part took the message.
func (vw *view) partsMsg(msg tea.Msg) (tea.Cmd, bool) {
	for i := range vw.tabs {
		if part := vw.tabs[i].part; part != nil {
			if cmd, ok := part.Update(msg); ok {
				return cmd, true
			}
		}
	}

	return nil, false
}

// resizeParts fits each tab's part to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: the commands the parts start, such as loading pages a larger list shows, or nil.
func (vw *view) resizeParts(area layout.Rect) tea.Cmd {
	var cmds []tea.Cmd

	for i := range vw.tabs {
		if part := vw.tabs[i].part; part != nil {
			cmds = append(cmds, part.Resize(area))
		}
	}

	return tea.Batch(cmds...)
}

// runtime returns what a tab's view reaches outside itself through: the player, the calls and
// loads, the playback state, the favorites while gofi keeps them, and the lineup, which counts
// what the tab lists and logs the failures of its calls under the tab's title.
//
// Parameters:
//   - t: the tab.
//
// Returns:
//   - *tuiview.Runtime: the runtime.
func (m *Model) runtime(t tab) *tuiview.Runtime {
	spec := m.view.spec(t)

	// A nil library must reach the view as no lister at all.
	var favs tuiview.FavoriteLister

	if m.opts.Favorites != nil {
		favs = m.opts.Favorites
	}

	lineup := tabLineup{lineup: m.lineup, kind: spec.count, log: &m.log, title: spec.title}

	return &tuiview.Runtime{
		Player:    m.ctrl,
		Lineup:    lineup,
		Favorites: favs,
		Call:      m.call,
		Load:      m.loadItems,
		State:     m.snapshot,
		Gone:      m.unavailable,
		Now:       m.view.now,
	}
}
