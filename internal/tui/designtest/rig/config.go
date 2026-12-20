// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Config is what a rig builds the TUI over. Its zero value builds the TUI over the local files of
// the session's empty index.
type Config struct {
	// States are the playback snapshots a program that [Rig.Attach] runs hears, or nil for none.
	States playback.Subscriber
	// Settings are stored by name before the TUI is built, over the rig's own: ui.appearance dark,
	// ui.first_run false and ui.motion false. With the rig's own, the TUI draws in gofi dark, shows
	// no first run, and shows each change at once. A test stores another value here to change
	// any of them.
	Settings map[string]string
	// Options changes the options the TUI is built from, such as giving it a fake keeper, or is nil
	// to change nothing.
	Options func(opts *assembly.Options)
	// Session is the session the TUI keeps its settings and its index in, or is nil for a session of
	// the rig's own in a directory of the test's.
	//
	// Whoever opened the session closes it. A test hands one over to keep its libraries in the
	// session's store.
	Session *session.Session
	// Favorites keeps the favorites the views mark and list, or is nil for a TUI without favorites.
	//
	// Options can still change it.
	Favorites *favorites.Library
	// Playlists keeps gofi's own playlists, which the Playlists view lists first, or is nil for a
	// TUI that keeps none.
	//
	// Options can still change it.
	Playlists *playlists.Library
	// History keeps the plays, which the Playlists view lists as Recently played, or is nil for none.
	//
	// Options can still change it.
	History *history.Log
	// Directory is the radio directory Browse asks, or is nil for a TUI without Browse.
	//
	// Options can still change it.
	Directory *radiotest.Directory
	// FFmpeg is the ffmpeg gofi found, which decides what the Radio view says decodes each station,
	// or is nil for a gofi without ffmpeg.
	//
	// Options can still change it.
	FFmpeg *ffmpeg.Decoder
	// Accounts keeps the accounts whose details the Sources view shows, or is nil for no accounts.
	//
	// It lists and removes them and puts them in search. Options can still change it.
	Accounts *accountstest.SourceAdmin
	// SignIn declares the kinds of source and serves the add, sign-in and Edit dialogs, or is nil
	// for none.
	//
	// Its YouTube fake, when it has one, also checks yt-dlp and finds the browsers for the YouTube
	// dialogs. Options can still change it.
	SignIn *accountstest.Accounts
	// Themes keeps and reads the themes imported through the Import theme dialog and the theme editor
	// saves, or is nil for a TUI whose Import theme dialog does not open.
	//
	// Options can still change it.
	Themes *settingstest.ThemeFiles
	// Library keeps, counts and scans the music folders the first run picks, or is nil for the
	// session's index.
	//
	// It also reads the folders for the Sources view. Options can still change it.
	Library *library.MusicSetup
	// Secrets opens the secrets store before a flow that keeps credentials opens, or is nil for a
	// TUI whose flows open at once.
	//
	// Options can still change it.
	Secrets *accountstest.SecretsKeeper
	// Recent reads the log entries the Settings view's Log section shows, or is nil for none.
	//
	// Options can still change it.
	Recent logging.Reader
	// Dirs are gofi's directories as the Settings view names them, or nil for the session's.
	//
	// Options can still change them.
	Dirs *dirs.Dirs
	// Log receives the TUI's errors, or is nil for a log that keeps nothing.
	//
	// Its level is the one the Settings view names. Options can still change it.
	Log *zerolog.Logger
	// Terminals finds the terminals the Settings view's Terminal picker offers, or is nil to
	// offer none.
	//
	// Options can still change it.
	Terminals *settingstest.BoardTerminals
	// Desktop checks the desktop's notification service for the Settings view, or is nil for no
	// check.
	//
	// Options can still change it.
	Desktop doctor.DesktopProbe
	// Scrobble links and unlinks the scrobbling services and reads how they are linked, or is
	// nil for none.
	//
	// Options can still change it.
	Scrobble *settingstest.Scrobbler
	// Sources are the sources the TUI lists, the local files first and then the others by name,
	// or nil for the local files of the session's index.
	Sources []source.Connection
	// Platform is what the system supports, which decides the Settings view's Desktop section's
	// rows.
	//
	// Its zero value supports nothing. Options can still change it.
	Platform platform.Features
	// HoldTimers leaves each command that waits on a timer waiting until the test ends. A toast
	// then still shows while the test reads the frame.
	HoldTimers bool
}

// options returns the options of a TUI over the rig's session and sources.
//
// The TUI takes its settings, its directories and its index from the session, with a stations
// library over the session's store. It also takes each library, fake and Settings view hook the
// config has. It logs nothing unless the config has a log.
//
// Parameters:
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *assembly.Options: the options.
func (r *Rig) options(cfg *Config) *assembly.Options {
	sess, kept := r.Session, stations.NewLibrary(r.Session.Store)

	opts := &assembly.Options{
		Log: zerolog.Nop(), Sources: r.sources, Events: nil, Stop: nil, RadioArt: nil,
		Radio: assembly.RadioOptions{Stations: kept, Listing: kept, Directory: nil, Picks: nil},
		Hooks: assembly.SettingsHooks{
			Scanner: nil, Scrobble: nil, Terminals: nil, Desktop: nil, Dirs: sess.Dirs,
			Platform: platform.Features{Integrations: false, Attach: false}, Log: nil,
		},
		Accounts: nil, Backend: sess,
		Library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil, Articles: nil,
		}),
		SignIn: nil, YouTube: assembly.YouTubeTools{Probe: nil, Browsers: nil}, Secrets: nil, ThemeFiles: nil,
		ReadTheme: nil, Covers: nil, FFmpeg: cfg.FFmpeg, Settings: sess.Settings, Playlists: cfg.Playlists,
		Favorites: cfg.Favorites, History: cfg.History, Articles: catalog.DefaultArticles,
	}

	// A nil fake is left out of the options. The TUI then gets none in place of a nil fake.
	if cfg.Accounts != nil {
		opts.Accounts = cfg.Accounts
	}

	if cfg.Directory != nil {
		opts.Radio.Directory = cfg.Directory
	}

	if cfg.SignIn != nil {
		opts.SignIn = cfg.SignIn
	}

	if cfg.SignIn != nil && cfg.SignIn.YouTube != nil {
		opts.YouTube = assembly.YouTubeTools{Probe: cfg.SignIn.YouTube.Probe, Browsers: cfg.SignIn.YouTube.Browsers}
	}

	if cfg.Secrets != nil {
		opts.Secrets = cfg.Secrets
	}

	if cfg.Library != nil {
		opts.Library = cfg.Library
	}

	if cfg.Themes != nil {
		opts.ThemeFiles, opts.ReadTheme = cfg.Themes, cfg.Themes.ReadTheme
	}

	r.settingsHooks(cfg, opts)

	return opts
}

// settingsHooks hands the TUI the config's directories, log, platform, terminals, desktop check,
// scrobbling links and log entries, each in place of the rig's own where the config has one.
//
// Parameters:
//   - cfg: what to build the TUI over.
//   - opts: the options, which it changes.
func (*Rig) settingsHooks(cfg *Config, opts *assembly.Options) {
	opts.Hooks.Platform, opts.Hooks.Desktop = cfg.Platform, cfg.Desktop

	if cfg.Dirs != nil {
		opts.Hooks.Dirs = *cfg.Dirs
	}

	if cfg.Log != nil {
		opts.Log = *cfg.Log
	}

	if cfg.Terminals != nil {
		opts.Hooks.Terminals = cfg.Terminals
	}

	if cfg.Scrobble != nil {
		opts.Hooks.Scrobble = cfg.Scrobble
	}

	if cfg.Recent != nil {
		opts.Hooks.Log = cfg.Recent
	}
}

// Put lists a source in place of any with its key, as an add, a sign-in again or an edit puts it
// in the registry.
//
// The TUI takes the listing that follows, as the running program does. Every command that
// listing starts runs.
//
// Parameters:
//   - conn: the source.
func (r *Rig) Put(conn *source.Connection) {
	r.tb.Helper()

	r.sources.Put(conn)
	r.relist("put")
}

// Remove takes the source with key out of the registry, as a removal through the running gofi
// does.
//
// The TUI takes the listing that follows, as the running program does. Every command that
// listing starts runs.
//
// Parameters:
//   - key: the source's key.
func (r *Rig) Remove(key string) {
	r.tb.Helper()

	r.sources.Remove(key)
	r.relist("removal")
}

// relist hands the TUI the listing the registry publishes after a change and runs every command
// it starts.
//
// It fails the test when the registry publishes none.
//
// Parameters:
//   - change: the change, such as put or removal, as the failure names it.
func (r *Rig) relist(change string) {
	r.tb.Helper()

	select {
	case listing := <-r.listings:
		r.Send(ask.ListedMsg{Listing: listing})
	default:
		require.Fail(r.tb, "the registry publishes no listing after a "+change)
	}
}
