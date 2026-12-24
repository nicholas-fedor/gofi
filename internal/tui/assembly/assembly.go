// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package assembly

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/specs"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tablist"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
)

// Parts are the owners of a TUI as [Assemble] connects them.
//
// An owner built first calls one built after it through the parts, which it reads as each call
// runs.
type Parts struct {
	// Options are the options the TUI was built with, as a copy of those handed in.
	Options *Options
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// state is the latest playback snapshot.
	state *playback.State
	// motion is the clock of the animations.
	motion *motion.Motion
	// toasts is the stack of notifications.
	toasts *toast.Stack
	// reports holds the scrobbler's latest report.
	reports *scrobble.Reports
	// follower holds the sources and what the TUI learns of each.
	follower *sourcelist.Follower
	// active holds which source is active.
	active *active.Sources
	// themes holds the themes the TUI paints with.
	themes *themes.Themes
	// dialogs hosts the dialogs that show over the views.
	dialogs *dialog.Host
	// panel is the main panel.
	panel *panel.Panel
	// Screen is the root model.
	Screen *screen.Model
	// views are the views of the main panel.
	views tablist.Views
	// folder is the folder the first run offers, such as ~/Music.
	folder string
}

// Assemble builds every owner of a TUI over a copy of opts, connects them, and builds the root
// model over them.
//
// The screen is painted and the first run's Welcome dialog is opened only once the parts have the
// model. Every owner that reads the model from the parts then finds it.
//
// Parameters:
//   - ctx: the context the work of the TUI runs under, and the root of the source requests.
//   - ctrl: the controller the TUI drives.
//   - opts: the options, which the parts copy.
//   - first: what the TUI read as it starts.
//
// Returns:
//   - *Parts: the parts, with the root model and every owner it holds.
func Assemble(ctx context.Context, ctrl Controls, opts *Options, first *Start) *Parts {
	own, reports, follower := *opts, scrobble.NewReports(), sourcelist.NewFollower(first.Listed)
	clock := motion.New(time.Now, first.UI.Motion)
	parts := &Parts{
		Options: &own, folder: format.HomePath(dirs.Music()), run: ask.Under(ctx), state: new(playback.State),
		motion: clock, toasts: toast.New(clock), reports: &reports, follower: follower,
		active: active.NewSources(ctx, follower),
		themes: nil, dialogs: nil, panel: nil, Screen: nil, views: tablist.Views{},
	}

	follower.KeepArt(source.RadioKey, opts.RadioArt)
	follower.KeepArt(source.PodcastKey, opts.PodcastArt)

	parts.themes = parts.newThemes(first)
	parts.dialogs = parts.newDialogs(ctx)
	parts.views = parts.newViews(ctx, ctrl)
	parts.panel = parts.newPanel(ctx)
	parts.Screen = parts.newScreen(ctx, ctrl, first)

	parts.themes.Repaint()

	if first.Welcome {
		parts.Screen.Welcome()
	}

	return parts
}

// dialogSpecs returns the spec of every dialog over the options and the themes as they are now. A
// dialog then opens over the themes, the window, and the pick of the moment it is requested.
//
// Returns:
//   - []dialog.Spec: the specs.
func (p *Parts) dialogSpecs() []dialog.Spec {
	opts := p.Options

	return specs.List(&specs.Deps{
		Playlists: opts.Playlists, Stations: opts.Radio.Stations, Secrets: opts.Secrets,
		Refused:  func() bool { return p.dialogs.Refuse(p.Screen.Size()) },
		Scrobble: opts.Hooks.Scrobble, Accounts: opts.SignIn, Logins: p.views.Sources.YouTubeLogin,
		Tools: &opts.YouTube,
		Listed: func(key string) bool {
			_, ok := p.follower.ByKey(key)

			return ok
		},
		Themes: p.themes.List, ThemeFiles: opts.ThemeFiles, ReadTheme: opts.ReadTheme, Repaint: p.themes.Repaint,
		Setup: opts.Library, Settings: opts.Settings, Apply: p.themes.Apply, KeepTheme: p.themes.KeepPick,
		Kept: p.themes.Held, Folder: p.folder, Detected: p.themes.Detected(), History: opts.History,
		Sources: p.follower,
	})
}

// newDialogs returns the host of the dialogs, which run their work under ctx and the clock, push
// their toasts onto the TUI's, and open over the specs of the moment.
//
// Parameters:
//   - ctx: the context the dialogs' work runs under.
//
// Returns:
//   - *dialog.Host: the host.
func (p *Parts) newDialogs(ctx context.Context) *dialog.Host {
	return dialog.NewHost(&dialog.HostDeps{
		Runtime: &dialog.Runtime{Ctx: ctx, Run: p.run, Now: time.Now}, Toasts: p.toasts,
		Specs: p.dialogSpecs, Repaint: p.themes.Repaint,
		CloseSettings: func() { p.panel.Cover().CloseSettings() },
	})
}

// newPanel returns the main panel over the views, with the Albums tab open.
//
// Parameters:
//   - ctx: the context the warms run under.
//
// Returns:
//   - *panel.Panel: the panel.
func (p *Parts) newPanel(ctx context.Context) *panel.Panel {
	opts, views := p.Options, &p.views

	// A TUI without favorites or stations hands the main panel none at all.
	var (
		favs panel.Favorites
		kept marks.Stations
	)

	if opts.Favorites != nil {
		favs = opts.Favorites
	}

	if opts.Radio.Stations != nil {
		kept = opts.Radio.Stations
	}

	return panel.New(ctx, &panel.Deps{
		Log: &opts.Log, Run: p.run, Now: time.Now, Search: views.Search, NowPlaying: views.NowPlaying,
		NewSettings: views.NewSettings, SettingsNoted: settingsview.Noted, Scanner: opts.Hooks.Scanner,
		Toasts: p.toasts, AddTo: views.AddTo, Lists: views.Lists, Queue: views.Queue, SourcesView: views.Sources,
		Favorites: favs, Stations: kept, Sources: p.active, Kinds: opts.SignIn, Follower: p.follower,
		Beneath: p.dialogs.BeneathOpen,
		Control: func(key string) any { return transport.ControlZone{Key: key} },
		Key:     func(key string) tea.Cmd { return p.Screen.Key(key) },
		Entries: views.Entries(), Open: panelview.TabAlbums,
	})
}

// newScreen returns the root model over the main panel, the dialogs, and the themes. The model has
// the player's transport keys, the Up next panel, the covers, and the quit rules.
//
// Parameters:
//   - ctx: the context the covers load under.
//   - ctrl: the controller the keys and the Up next panel drive.
//   - first: what the TUI read as it starts.
//
// Returns:
//   - *screen.Model: the model.
func (p *Parts) newScreen(ctx context.Context, ctrl Controls, first *Start) *screen.Model {
	opts := p.Options

	return screen.New(ctx, &screen.Deps{
		Log: &opts.Log, Run: p.run, State: p.state, Toasts: p.toasts, Reports: p.reports, Follower: p.follower,
		Kinds: opts.SignIn, Sources: p.active, Panel: p.panel, Dialogs: p.dialogs, Themes: p.themes, Ctrl: ctrl,
		Covers: opts.Covers, CoverArt: first.UI.CoverArt, Stop: opts.Stop, Quits: first.Quits, Mouse: first.UI.Mouse,
		Motion: p.motion,
	})
}

// newThemes returns the themes the TUI paints with, over the themes and the pick the settings name.
//
// They reach the theme editor, the Settings view, and the window as each call runs.
//
// Parameters:
//   - first: what the TUI read as it starts.
//
// Returns:
//   - *themes.Themes: the themes, which paint nothing until they repaint.
func (p *Parts) newThemes(first *Start) *themes.Themes {
	return themes.New(&themes.Deps{
		Log: &p.Options.Log, Run: p.run, Files: p.Options.ThemeFiles, Store: p.Options.Settings, Toasts: p.toasts,
		Draft:    func() (*theme.Theme, bool) { return p.dialogs.Draft() },
		Settings: func() panelview.Settings { return p.panel.Cover().Settings() },
		Beneath:  func() bool { return p.dialogs.BeneathOpen() },
		Area:     func() layout.Rect { return layout.MainPanel(p.Screen.Size()) },
		Themes:   first.Themes, Name: first.UI.Theme, Mode: first.UI.Appearance,
	})
}

// newViews returns every view over its tab's runtime.
//
// Parameters:
//   - ctx: the context the views' requests run under.
//   - ctrl: the controller the views play through.
//
// Returns:
//   - tablist.Views: the views.
func (p *Parts) newViews(ctx context.Context, ctrl Controls) tablist.Views {
	opts := p.Options

	return tablist.New(ctx, &tablist.Deps{
		Log: &opts.Log, Run: p.run, Player: ctrl, State: p.snapshot, Sources: p.active, Follower: p.follower,
		Radio: &opts.Radio, FFmpeg: opts.FFmpeg, Playlists: opts.Playlists, Favorites: opts.Favorites,
		Articles: opts.Articles,
		History:  opts.History, Accounts: opts.Accounts, Backend: opts.Backend, Folders: opts.Library,
		Ytdlp: opts.YouTube.Probe,
		Kinds: opts.SignIn, Scrobble: p.reports, Toasts: p.toasts,
		SourceName:  func(key string) string { return p.panel.Listed().SourceName(key) },
		SourceTitle: func(key string) string { return p.panel.Listed().SourceTitle(key) },
		Changed:     func(kind changes.Kind) tea.Cmd { return p.panel.LibraryChanged(kind) },
		Covered:     func() bool { return p.panel.Cover().Menu() != nil || p.dialogs.Opened() },
		Settings: &tablist.SettingsDeps{
			Exporter: opts.ThemeFiles, Themes: p.themes, Settings: opts.Settings, Hooks: opts.Hooks,
		},
	})
}

// snapshot returns the latest playback snapshot, which the views and the Up next list act on.
//
// Returns:
//   - *playback.State: the snapshot.
func (p *Parts) snapshot() *playback.State {
	return p.state
}
