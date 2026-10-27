// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// tuiOptions returns what the TUI works with: the sources startup connected, the keepers, the
// managers of each kind of source, which add, sign in to again and edit the sources the flows ask
// for, the stations library, the art cache and the audio devices.
//
// Parameters:
//   - started: the started player: the session with the settings, the store and the
//     directories, the sources startup connected, the radio-browser.info client and the picks,
//     the keepers, the ffmpeg decoder and the audio output, the art cache, and the logger the
//     TUI writes to.
//   - stop: stops gofi serve, for the quit keys of an attached TUI, or nil when the TUI is gofi
//     itself.
//
// Returns:
//   - *tui.Options: the options.
func tuiOptions(started *player, stop func()) *tui.Options {
	sess, srcs, keep, devices, art, log := started.sess, started.srcs, started.keep, started.devices, started.art,
		started.log
	over := e2eenv.Read()
	radio := stations.NewLibrary(sess.Store, keep.favorites.Library)

	return &tui.Options{
		Log: *log, Connections: srcs.conns,
		Radio: tui.RadioOptions{Stations: radio, Listing: radio, Directory: srcs.directory, Picks: srcs.picks},
		Hooks: tui.SettingsHooks{
			Scanner: keep.library, Scrobble: keep.scrobble, Desktop: notify.Probe, Dirs: sess.Dirs,
			Terminals: terminal.NewFinder(terminal.SystemDirs()), Platform: platform.Here(),
		},
		Accounts: keep.accounts, Backend: sess, Library: keep.library,
		SignIn: keep.accounts, Subsonic: subsonic.NewManager(keep.accounts),
		Jellyfin: jellyfin.NewManager(keep.accounts),
		Plex:     plex.NewManager(keep.accounts, cmp.Or(over.PlexTV, plex.DefaultTV)),
		YouTube: youtube.NewManager(keep.accounts, &youtube.ManagerOptions{
			Find: ytdlp.FindRunner, Probe: ytdlp.Probe, Links: srcs.links, Poll: 0,
			Endpoints: youtube.Endpoints{Google: over.Google, LoopbackMedia: over.LoopbackMedia},
		}),
		SoundCloud: soundcloud.NewManager(keep.accounts, soundcloud.ListenAddress, over.SoundCloud),
		Secrets:    keep.secrets, ThemeFiles: theme.NewKeeper(sess.Dirs.Themes()), Covers: art,
		FFmpeg: devices.ffmpeg, Settings: sess.Settings, Output: devices.output,
		Playlists: keep.playlists.Library, Favorites: keep.favorites.Library, History: keep.history.Log,
		Stop: stop,
	}
}
