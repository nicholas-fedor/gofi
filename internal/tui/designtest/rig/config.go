// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
)

// Config is what a rig builds the TUI over. Its zero value builds the TUI over the local files of
// the session's empty index.
type Config struct {
	// Settings are stored by name before the TUI is built, over the rig's own: ui.appearance dark
	// and ui.first_run false. So the TUI draws in gofi dark and shows no first run unless a test
	// asks for them.
	Settings map[string]string
	// Options changes the options the TUI is built from, such as to hand it a fake keeper, or is
	// nil to change nothing.
	Options func(opts *assembly.Options)
	// States are the playback snapshots a program that [Rig.Attach] runs hears, or nil for none.
	States playback.Subscriber
	// Sources are the sources the TUI lists, the local files first and then the others by name,
	// or nil for the local files of the session's index.
	Sources []source.Connection
	// HoldTimers leaves each command that waits on a timer waiting until the test ends, so a
	// toast stays up while the test reads the frame.
	HoldTimers bool
}

// options returns the options of a TUI over the rig's session and sources: its settings, its
// directories and its index, with a stations library over its store and no accounts. The TUI logs
// nothing.
//
// Returns:
//   - *assembly.Options: the options.
func (r *Rig) options() *assembly.Options {
	sess, kept := r.Session, stations.NewLibrary(r.Session.Store)

	return &assembly.Options{
		Log: zerolog.Nop(), Sources: r.sources, Events: nil, Stop: nil,
		Radio: assembly.RadioOptions{Stations: kept, Listing: kept, Directory: nil, Picks: nil},
		Hooks: assembly.SettingsHooks{
			Scanner: nil, Scrobble: nil, Terminals: nil, Desktop: nil, Dirs: sess.Dirs,
			Platform: platform.Features{Integrations: false, Attach: false},
		},
		Accounts: nil, Backend: sess,
		Library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil,
		}),
		SignIn: nil, YouTube: assembly.YouTubeTools{Probe: nil, Browsers: nil}, Secrets: nil, ThemeFiles: nil,
		ReadTheme: nil, Covers: nil, FFmpeg: nil, Settings: sess.Settings, Playlists: nil, Favorites: nil, History: nil,
	}
}
