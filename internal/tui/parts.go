// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tablist"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// registerParts builds the views' runtimes, every view over its tab's runtime, and the main panel
// that holds them.
//
// Parameters:
//   - warms: readies the item under the cursor to start sooner.
func (m *Model) registerParts(warms *warm.Warms) {
	// A model without favorites hands the views no lister at all.
	var favs panelview.FavoriteLister

	if m.opts.Favorites != nil {
		favs = m.opts.Favorites
	}

	m.runtimes = active.NewRuntimes(&active.RuntimeDeps{
		Ctx: m.ctx, Player: m.ctrl, Favorites: favs, Run: m.run, Call: m.call, State: m.snapshot,
		Gone: m.follower.Availability, Now: m.view.now, Sources: m.lineup, Log: &m.log,
	})

	admin := m.opts.Admin

	views := tablist.New(&tablist.Deps{
		Log: &m.log, Run: m.run, Runtimes: m.runtimes, Sources: m.lineup, Follower: m.follower,
		Radio: &m.opts.Radio, FFmpeg: m.opts.FFmpeg, Playlists: m.opts.Playlists, Favorites: m.opts.Favorites,
		History: m.opts.History, Accounts: admin, Backend: admin, Folders: admin, Kinds: m.opts.SignIn,
		Scrobble: &m.view.scrobble, Toasts: &m.view.toasts,
		SourceName:  func(key string) string { return sidebarName(m.view.lineup, m.view.kinds, key) },
		SourceTitle: func(key string) string { return sourceTitle(m.view.lineup, m.view.kinds, key) },
		Changed:     func(kind changes.Kind) tea.Cmd { return m.view.panel.LibraryChanged(kind) },
		Covered:     func() bool { return m.view.panel.Cover().Menu() != nil || m.view.dialogs.Opened() },
	})

	m.view.panel = m.newPanel(&views, warms)
}

// newPanel returns the main panel over the views, which opens the Settings view over the model's
// options as they are when it opens.
//
// Parameters:
//   - views: the views of the main panel.
//   - warms: readies the item under the cursor to start sooner.
//
// Returns:
//   - *panel.Panel: the panel, with the Albums tab open.
func (m *Model) newPanel(views *tablist.Views, warms *warm.Warms) *panel.Panel {
	// A model without favorites or stations hands the main panel none at all.
	var (
		favs panel.Favorites
		kept marks.Stations
	)

	if m.opts.Favorites != nil {
		favs = m.opts.Favorites
	}

	if m.opts.Radio.Stations != nil {
		kept = m.opts.Radio.Stations
	}

	open := func() panelview.Settings { return m.newSettings(views.NowPlaying, views.Sources) }

	return panel.New(&panel.Deps{
		Log: &m.log, Run: m.run, Now: func() time.Time { return m.view.now() }, Search: views.Search,
		NowPlaying: views.NowPlaying, NewSettings: open, SettingsNoted: m.settingsNoted, Scanner: m.opts.Hooks.Scanner,
		Toasts: &m.view.toasts, AddTo: views.AddTo, Lists: views.Lists, Queue: views.Queue, SourcesView: views.Sources,
		Favorites: favs, Stations: kept, Sources: m.lineup, Follower: m.follower,
		Warm: warms, Beneath: func() bool { return m.view.dialogs.BeneathOpen() },
		CountLocal: m.countLocal, Control: func(key string) any { return transport.ControlZone{Key: key} },
		Key: m.key, Entries: views.Entries(), Open: panelview.TabAlbums,
	})
}
