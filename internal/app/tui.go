// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/ipc/attach"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// tuiOptions returns what the TUI works with:
//   - the sources startup connected.
//   - the keepers.
//   - the managers of each kind of source. They add, sign in to again and edit the sources for
//     the TUI's flows.
//   - the stations library.
//   - the art cache.
//   - the audio devices.
//
// Parameters:
//   - started: the started player. The TUI takes its session with the settings, the store and
//     the directories. It also takes the sources startup connected, the radio-browser.info client
//     and the picks, and the keepers. Last come the ffmpeg decoder and the audio output, the art
//     cache, and the logger the TUI writes to.
//   - stop: stops gofi serve for the quit keys of an attached TUI. It is nil when the TUI is gofi
//     itself.
//
// Returns:
//   - *assembly.Options: the options.
func tuiOptions(started *player, stop func()) *assembly.Options {
	sess, srcs, keep, devices, art, log := started.sess, started.srcs, started.keep, started.devices, started.art,
		started.log

	return &assembly.Options{
		Log: *log, Sources: srcs.registry, Events: started.events, RadioArt: srcs.radio,
		Radio: assembly.RadioOptions{
			Stations: keep.stations, Listing: keep.stations, Directory: srcs.directory, Picks: srcs.picks,
		},
		Hooks: assembly.SettingsHooks{
			Scanner: keep.library, Scrobble: keep.scrobble, Desktop: notify.Probe, Dirs: sess.Dirs,
			Terminals: terminal.NewFinder(terminal.SystemDirs()),
			Platform:  platform.Features{Integrations: bus.Supported, Attach: attach.CanAttach()},
			Log:       started.recent,
		},
		Accounts: keep.accounts, Backend: sess, Library: keep.library,
		SignIn:  keep.accounts,
		YouTube: assembly.YouTubeTools{Probe: ytdlp.Probe, Browsers: browsers.Find},
		Secrets: keep.secrets, ThemeFiles: keeper.NewKeeper(sess.Dirs.Themes()), ReadTheme: importer.ReadTheme,
		Covers: art,
		FFmpeg: devices.ffmpeg, Settings: sess.Settings,
		Playlists: keep.playlists, Favorites: keep.favorites, History: keep.history, Articles: srcs.articles.Current,
		Stop: stop,
	}
}
