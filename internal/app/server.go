// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// newServer returns the IPC server of the running gofi. It serves the playback methods of
// playback/remote and the settings. It also serves the methods of the libraries, the sources in
// search and the index, through the keepers the TUI lists them from.
//
// Parameters:
//   - started: the started player. The commands drive its controller. The server uses its
//     session with the settings and the store, its sources and its keepers. It also uses the
//     events that tell the TUI of a source a command puts in search, and the logger for the
//     server's failures.
//   - takeover: hosts the terminals that attach to gofi serve, or nil when gofi runs its own TUI
//     or the system cannot pass a terminal over the socket.
//   - quit: stops gofi serve when a client asks, or nil when gofi runs its own TUI.
//
// Returns:
//   - *ipc.Server: the server, not yet serving.
func newServer(started *player, takeover ipc.Takeover, quit func()) *ipc.Server {
	keep, srcs := started.keep, started.srcs

	playing := remote.Deps{
		Ctrl: started.ctrl, Folders: keep.library, Paths: index.NewCatalog(started.sess.Store, source.LocalKey),
		Stations: keep.stations, Links: srcs.registry,
	}

	srv := ipc.NewServer(&ipc.ServerOptions{Takeover: takeover, Quit: quit, Log: started.log})

	settings.Serve(srv, started.sess.Settings)
	remote.Serve(srv, playing)
	playlists.Serve(srv, keep.playlists, started.ctrl, playing)
	favorites.Serve(srv, keep.favorites)
	history.Serve(srv, keep.history)
	stations.Serve(srv, keep.stations)
	podcasts.Serve(srv, srcs.pods, playing)
	manager.ServeSearch(srv, manager.NewSearchPicker(keep.accounts, started.events.SearchChanged))
	scan.Serve(srv, keep.library)
	doctor.Serve(srv, started.ctrl, started.devices.ffmpeg)

	return srv
}

// kinds returns the kind of each source gofi signs in to and plays from. A Jellyfin server sends
// the formats ffmpeg decodes as they are while ffmpeg is installed.
//
// Parameters:
//   - over: the end-to-end tests' addresses of plex.tv, SoundCloud and Google, or none.
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func kinds(over *e2eenv.Overrides, ff *ffmpeg.Decoder) map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: accounts.SignInPoll, FFmpeg: ff != nil},
		accounts.KindPlex:       plex.Kind{TV: cmp.Or(over.PlexTV, tv.DefaultTV), Poll: accounts.SignInPoll},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: auth.ListenAddress, Base: over.SoundCloud},
		accounts.KindYouTube: youtube.Kind{
			Find: ytdlp.FindRunner, Poll: 0,
			Ends: youtube.Endpoints{Google: over.Google, LoopbackMedia: over.LoopbackMedia},
		},
	}
}
