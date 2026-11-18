// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The lineup serves the views that list from the sources beside the tabs.
var (
	_ searchview.Lineup  = (*active.TabSources)(nil)
	_ sourcesview.Lineup = (*active.TabSources)(nil)
)

// register makes a view the part of a tab.
//
// Parameters:
//   - t: the tab.
//   - part: the tab's view.
func (vw *view) register(t panelview.TabNumber, part panelview.View) {
	for i := range vw.tabs {
		if vw.tabs[i].tab.Number == t {
			vw.tabs[i].part = part
		}
	}
}

// registerParts builds the tabs' views that are parts, each over its tab's runtime, and makes
// each its tab's part: the Queue, the Albums, the Tracks, the Artists, the Playlists, the Radio
// and the Sources views. It also builds the Search view, which shows over the open tab. The Artists view lists
// one artist's albums in the order the Albums tab keeps for them. The Playlists view lists the
// sources that keep playlists, gofi's own lists first.
//
// Parameters:
//   - lists: gofi's own lists, which the Playlists view lists first, or nil while gofi keeps none.
func (m *Model) registerParts(lists *library.Lists) {
	// A nil library must reach the view as no lister at all.
	var builtins detail.Builtins

	if lists != nil {
		builtins = lists
	}

	m.view.lists = playlistsview.New(m.runtime(panelview.TabPlaylists), playlistsview.Deps{
		Library: ownLibrary(&m.opts), Builtins: builtins, Sources: m.playlistSources, Load: m.loadPlaylistItems,
		SourceName: func(key string) string { return sidebarName(m.view.lineup, m.view.kinds, key) },
		Stations:   m.opts.Radio.Stations,
	})
	m.view.radio = radio.New(m.runtime(panelview.TabRadio), m.radioDeps())

	admin := m.opts.Admin

	m.view.sources = sourcesview.New(m.runtime(panelview.TabSources), sourcesview.Deps{
		Lineup:   m.lineup.ForTab(sourcelist.CountAlbums, &m.log, sourcesview.Title),
		Accounts: admin, Backend: admin, Folders: admin, Log: &m.log, Kinds: addKinds(m.opts.SignIn),
	})
	m.view.nowPlaying = nowplaying.New(m.viewRuntime(), nowplaying.Deps{
		Reports: &m.view.scrobble, ServiceName: scrobble.LabelOf,
		SourceName: func(key string) string { return sourceTitle(m.view.lineup, m.view.kinds, key) },
	})
	m.view.search = searchview.New(m.viewRuntime(), searchview.Deps{
		Lineup:       m.lineup.ForTab(sourcelist.CountAlbums, &m.log, searchview.Title),
		Asker:        nil,
		LoadPlaylist: m.loadPlaylistItems,
	})

	m.view.queue = queue.New(m.runtime(panelview.TabQueue))
	m.view.albums = albumsview.New(m.runtime(panelview.TabAlbums))
	m.view.tracks = tracks.New(m.runtime(panelview.TabTracks))
	m.view.artists = artists.New(m.runtime(panelview.TabArtists), func() catalog.AlbumSort {
		return m.view.albums.ArtistOrder()
	})

	m.view.register(panelview.TabQueue, m.view.queue)
	m.view.register(panelview.TabAlbums, m.view.albums)
	m.view.register(panelview.TabTracks, m.view.tracks)
	m.view.register(panelview.TabArtists, m.view.artists)
	m.view.register(panelview.TabPlaylists, m.view.lists)
	m.view.register(panelview.TabRadio, m.view.radio)
	m.view.register(panelview.TabSources, m.view.sources)
}

// radioDeps returns what the Radio view lists from and changes: the options' stations, favorites
// and directory, and what decodes each station's stream, which follows its codec and whether
// ffmpeg is installed.
//
// Returns:
//   - *radio.Deps: the dependencies.
func (m *Model) radioDeps() *radio.Deps {
	opts, ff := &m.opts.Radio, m.opts.FFmpeg
	deps := &radio.Deps{
		Stations: opts.Listing, Favorites: nil,
		Decoder:   func(codec string) ffmpeg.Support { return ffmpeg.SupportFor(codec, ff) },
		Directory: opts.Directory, Noter: opts.Picks, Adder: nil,
	}

	// A nil library or editor must reach the view as none at all.
	if m.opts.Favorites != nil {
		deps.Favorites = m.opts.Favorites
	}

	if opts.Stations != nil {
		deps.Adder = opts.Stations
	}

	return deps
}

// addKinds returns the kinds the account dialog adds, in its order, as the add source menu lists
// them, each with the label accts declare of it.
//
// Parameters:
//   - accts: hands out what each kind declares, or nil.
//
// Returns:
//   - []sourcesview.AddKind: each kind with its label.
func addKinds(accts accountdialog.Accounts) []sourcesview.AddKind {
	declared := kind.Declared(accts)
	kinds := make([]sourcesview.AddKind, 0, len(declared))

	for i := range declared {
		kinds = append(kinds, sourcesview.AddKind{Name: declared[i].Name, Label: declared[i].Label})
	}

	return kinds
}

// menuPart returns the open tab's part while it shows a menu and no view shows in the tab's place.
//
// Returns:
//   - panelview.View: the part, or nil when no part shows a menu.
func (vw *view) menuPart() panelview.View { //nolint:ireturn // The parts are views of many types, held as View.
	part := vw.spec(vw.tab).part
	if part == nil || tabHidden(vw) || !part.Menu() {
		return nil
	}

	return part
}

// typingPart returns the part a field of which has the focus, in a layout that draws the main
// panel: the Settings view while it is open, or else the open tab's part while no view shows in
// the tab's place.
//
// Parameters:
//   - mode: the layout the terminal shows.
//
// Returns:
//   - panelview.View: the part, or nil when no part types.
//
//nolint:ireturn // The parts are views of many types, held as View.
func (vw *view) typingPart(mode layout.Mode) panelview.View {
	if !layout.Browses(mode) {
		return nil
	}

	var part panelview.View

	switch {
	case vw.settings != nil:
		part = vw.settings
	case !tabHidden(vw):
		part = vw.spec(vw.tab).part
	default:
	}

	if part == nil || !part.Typing() {
		return nil
	}

	return part
}

// typed hands a key press or pasted text to the part that types, as [panelview.View.Typing]
// describes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the part starts, or nil.
//   - bool: whether a part took the message.
func (m *Model) typed(msg tea.Msg) (tea.Cmd, bool) {
	part := m.view.typingPart(layout.For(m.width, m.height))
	if part == nil {
		return nil, false
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return part.Key(msg.String(), msg.Text)
	case tea.PasteMsg:
		return part.Update(msg)
	default:
		return nil, false
	}
}

// partsMsg offers a message to each part in turn, until one takes it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the part that took it starts, or nil.
//   - bool: whether a part took the message.
func (vw *view) partsMsg(msg tea.Msg) (tea.Cmd, bool) {
	for _, part := range vw.parts() {
		if cmd, ok := part.Update(msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// parts returns the views the TUI runs as parts: each tab's part, then the Now playing and the
// Search views and the Settings view while it is open, which show over the open tab.
//
// Returns:
//   - []panelview.View: the parts.
func (vw *view) parts() []panelview.View {
	var parts []panelview.View

	for i := range vw.tabs {
		if part := vw.tabs[i].part; part != nil {
			parts = append(parts, part)
		}
	}

	if vw.nowPlaying != nil {
		parts = append(parts, vw.nowPlaying)
	}

	if vw.search != nil {
		parts = append(parts, vw.search)
	}

	if vw.settings != nil {
		parts = append(parts, vw.settings)
	}

	return parts
}

// partsAll hands every part a message that each may follow, such as a playback snapshot or a
// change to one of gofi's own libraries.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands the parts start, such as listing the stations again, or nil.
func (vw *view) partsAll(msg tea.Msg) tea.Cmd {
	parts := vw.parts()
	cmds := make([]tea.Cmd, 0, len(parts))

	for _, part := range parts {
		cmd, _ := part.Update(msg)

		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// partMsg hands a tab's part a message, such as an album to open.
//
// Parameters:
//   - t: the tab.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the part starts, or nil.
func (vw *view) partMsg(t panelview.TabNumber, msg tea.Msg) tea.Cmd {
	part := vw.spec(t).part
	if part == nil {
		return nil
	}

	cmd, _ := part.Update(msg)

	return cmd
}

// resizeParts fits each part to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: the commands the parts start, such as loading pages a larger list shows, or nil.
func (vw *view) resizeParts(area layout.Rect) tea.Cmd {
	parts := vw.parts()
	cmds := make([]tea.Cmd, 0, len(parts))

	for _, part := range parts {
		cmds = append(cmds, part.Resize(area))
	}

	return tea.Batch(cmds...)
}

// runtime returns what a tab's view reaches outside itself through, as [Model.viewRuntime] gives
// it, with the tab's lineup, which counts what the tab lists and logs the failures of its calls
// under the tab's title.
//
// Parameters:
//   - t: the tab.
//
// Returns:
//   - *panelview.Runtime: the runtime.
func (m *Model) runtime(t panelview.TabNumber) *panelview.Runtime {
	spec := m.view.spec(t)
	rt := m.viewRuntime()

	rt.Lineup = m.lineup.ForTab(spec.tab.Count, &m.log, spec.tab.Title)

	return rt
}

// viewRuntime returns what a view reaches outside itself through, but for the lineup: the TUI's
// context, the player, the work, calls and loads, the playback state, the favorites while gofi
// keeps them, which items cannot play, and the clock.
//
// Returns:
//   - *panelview.Runtime: the runtime, with no lineup.
func (m *Model) viewRuntime() *panelview.Runtime {
	// A nil library must reach the view as no lister at all.
	var favs panelview.FavoriteLister

	if m.opts.Favorites != nil {
		favs = m.opts.Favorites
	}

	return &panelview.Runtime{
		Ctx:       m.ctx,
		Run:       m.run,
		Player:    m.ctrl,
		Lineup:    nil,
		Favorites: favs,
		Call:      m.call,
		Load:      m.loadItems,
		State:     m.snapshot,
		Gone:      m.follower.Availability,
		Now:       m.view.now,
	}
}
