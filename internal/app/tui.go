// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// tuiOptions returns what the TUI works with: the sources startup connected, the keepers, the
// managers of each kind of source, which add, sign in to again and edit the sources the flows ask
// for, the stations library, the art cache and the audio devices.
//
// Parameters:
//   - sess: the session with the settings, the store and the directories.
//   - srcs: the sources startup connected, the radio-browser.info client and the picks.
//   - keep: the keepers.
//   - devices: the ffmpeg decoder and the audio output.
//   - art: the art cache.
//   - log: the logger the TUI writes to.
//
// Returns:
//   - *tui.Options: the options.
func tuiOptions(
	sess *session.Session, srcs *playerSources, keep *keepers, devices *playback.Devices, art *covers.Cache,
	log *zerolog.Logger,
) *tui.Options {
	radio := stations.NewLibrary(sess.Store, keep.favorites.Library)

	return &tui.Options{
		Log: *log, Connections: srcs.conns,
		Radio: tui.RadioOptions{Stations: radio, Listing: radio, Directory: srcs.directory, Picks: srcs.picks},
		Hooks: tui.SettingsHooks{
			Scanner: keep.library, Scrobble: keep.scrobble, Desktop: notify.Probe, Dirs: sess.Dirs,
		},
		Accounts: keep.accounts, Backend: sess, Library: keep.library,
		Subsonic: subsonic.NewManager(keep.accounts), Jellyfin: jellyfin.NewManager(keep.accounts),
		Plex: plex.NewManager(keep.accounts, plex.TVBase()),
		YouTube: youtube.NewManager(keep.accounts, &youtube.ManagerOptions{
			Find: ytdlp.FindRunner, Probe: ytdlp.Probe, Links: srcs.links, Poll: 0,
		}),
		SoundCloud: soundcloud.NewManager(keep.accounts, soundcloud.ListenAddress),
		Secrets:    keep.secrets, ThemeFiles: theme.NewKeeper(sess.Dirs.Themes()), Covers: art,
		Store: sess.Store, FFmpeg: devices.FFmpeg, Settings: sess.Settings, Output: devices.Output,
		Playlists: keep.playlists.Library, Favorites: keep.favorites.Library, History: keep.history.Log,
	}
}
