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
	"github.com/nicholas-fedor/gofi/internal/tui/panel/cover"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The lineup serves the views that list from the sources beside the tabs.
var (
	_ searchview.Lineup  = (*active.TabSources)(nil)
	_ sourcesview.Lineup = (*active.TabSources)(nil)
)

// registerParts builds the tabs' views, each over its tab's runtime, and the tabs that hold them.
//
// The tabs are the Artists, the Albums, the Tracks, the Playlists, the Queue, the Radio and the
// Sources views, in strip order. It also builds the Search and the Now playing views and the cover
// that shows them, with the Settings view, over the open tab. The Artists view lists one artist's
// albums in the order the Albums tab keeps for them. The Playlists view lists the sources that
// keep playlists, gofi's own lists first.
//
// Parameters:
//   - lists: gofi's own lists, which the Playlists view lists first, or nil while gofi keeps none.
func (m *Model) registerParts(lists *library.Lists) {
	// A nil library must reach the view as no lister at all.
	var builtins detail.Builtins

	if lists != nil {
		builtins = lists
	}

	m.view.lists = playlistsview.New(m.runtime(playlistsview.Tab()), playlistsview.Deps{
		Library: ownLibrary(&m.opts), Builtins: builtins, Sources: m.playlistSources, Load: m.loadPlaylistItems,
		SourceName: func(key string) string { return sidebarName(m.view.lineup, m.view.kinds, key) },
		Stations:   m.opts.Radio.Stations,
	})
	m.view.radio = radio.New(m.runtime(radio.Tab()), m.radioDeps())

	admin := m.opts.Admin

	m.view.sources = sourcesview.New(m.runtime(sourcesview.Tab()), sourcesview.Deps{
		Lineup:   m.lineup.ForTab(sourcelist.CountAlbums, &m.log, sourcesview.Title),
		Accounts: admin, Backend: admin, Folders: admin, Log: &m.log, Kinds: addKinds(m.opts.SignIn),
	})

	now := nowplaying.New(m.viewRuntime(), nowplaying.Deps{
		Reports: &m.view.scrobble, ServiceName: scrobble.LabelOf,
		SourceName: func(key string) string { return sourceTitle(m.view.lineup, m.view.kinds, key) },
	})
	search := searchview.New(m.viewRuntime(), searchview.Deps{
		Lineup:       m.lineup.ForTab(sourcelist.CountAlbums, &m.log, searchview.Title),
		Asker:        nil,
		LoadPlaylist: m.loadPlaylistItems,
	})

	m.view.queue = queue.New(m.runtime(queue.Tab()))
	m.view.albums = albumsview.New(m.runtime(albumsview.Tab()))
	m.view.tracks = tracks.New(m.runtime(tracks.Tab()))
	m.view.artists = artists.New(m.runtime(artists.Tab()), func() catalog.AlbumSort {
		return m.view.albums.ArtistOrder()
	})

	m.view.tabs = tabs.New(&tabs.Deps{
		Entries: []tabs.Entry{
			{Tab: artists.Tab(), View: m.view.artists},
			{Tab: albumsview.Tab(), View: m.view.albums},
			{Tab: tracks.Tab(), View: m.view.tracks},
			{Tab: playlistsview.Tab(), View: m.view.lists},
			{Tab: queue.Tab(), View: m.view.queue},
			{Tab: radio.Tab(), View: m.view.radio},
			{Tab: sourcesview.Tab(), View: m.view.sources},
		},
		Open:   panelview.TabAlbums,
		Covers: func() []panelview.View { return m.view.cover.Views() },
	})
	m.view.cover = m.newCover(search, now)
}

// newCover returns the cover of the open tab, over the Search and Now playing views, which opens
// the Settings view over the model's options as they are when it opens.
//
// Parameters:
//   - search: the Search view.
//   - now: the Now playing view, whose audio output the Settings view names.
//
// Returns:
//   - *cover.Cover: the cover.
func (m *Model) newCover(search *searchview.State, now *nowplaying.State) *cover.Cover {
	return cover.New(&cover.Deps{
		Log: &m.log, Run: m.run, Tabs: m.view.tabs, Search: search, NowPlaying: now,
		NewSettings:   func() panelview.Settings { return m.newSettings(now) },
		SettingsNoted: func(msg tea.Msg) bool { return settingsview.Noted(msg, &m.log) },
		Scanner:       m.opts.Hooks.Scanner, Toasts: &m.view.toasts, AddTo: m.view.addTo,
		Beneath:   func() bool { return m.view.dialogs.BeneathOpen() },
		ListedKey: m.listedKey, Favorite: m.toggleFavorite, OpenAddTo: m.openAddTo,
		Browse: m.browse, Key: m.key,
	})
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
	case vw.cover.Settings() != nil:
		part = vw.cover.Settings()
	case !vw.cover.TabHidden():
		part = vw.tabs.Spec(vw.tabs.Current()).View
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

// runtime returns what a tab's view reaches outside itself through, as [Model.viewRuntime] gives
// it, with the tab's lineup, which counts what the tab lists and logs the failures of its calls
// under the tab's title.
//
// Parameters:
//   - tab: the tab.
//
// Returns:
//   - *panelview.Runtime: the runtime.
func (m *Model) runtime(tab panelview.Tab) *panelview.Runtime {
	rt := m.viewRuntime()

	rt.Lineup = m.lineup.ForTab(tab.Count, &m.log, tab.Title)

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
