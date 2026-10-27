// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/gofi"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// keepers change what the running gofi keeps, for the TUI's views and flows and for the
// commands over its socket alike, and tell the TUI of each change.
type keepers struct {
	// accounts lists, adds, removes and puts in search the sources.
	accounts *accounts.Manager
	// secrets holds the secrets store the flows keep credentials in.
	secrets *secrets.Holder
	// scrobble links and unlinks ListenBrainz and Last.fm.
	scrobble *scrobble.Linker
	// library keeps and scans the music folders.
	library *local.Indexer
	// stations makes the changes the gofi radio commands ask for.
	stations *stations.Keeper
	// playlists keeps gofi's own playlists.
	playlists playlists.Keeper
	// favorites keeps the favorites.
	favorites favorites.Keeper
	// history keeps the plays.
	history history.Keeper
}

// newKeepers returns the keepers of the running gofi. gofi's own playlists join the registry as
// the gofi source.
//
// Parameters:
//   - sess: the session with the settings and the store.
//   - srcs: the registered sources, the secrets store startup opened, and the connector.
//   - ctrl: the controller, whose queue loses the songs of a removed source.
//   - ff: the ffmpeg decoder, which the scans read lengths with, or nil.
//   - events: tell the TUI of each change.
//   - log: the logger for what the rescans of the music folders found.
//
// Returns:
//   - *keepers: the keepers.
func newKeepers(
	sess *session.Session, srcs *playerSources, ctrl *playback.Controller, ff *ffmpeg.Decoder, events *changes.Hub,
	log *zerolog.Logger,
) *keepers {
	path := sess.Dirs.SecretsFile()
	creds := secrets.NewHolder(srcs.creds, secrets.Locked(sess, path), secrets.KeepInFile(sess, path))
	client := srcs.http
	over := e2eenv.Read()
	ends := scrobble.DefaultEndpoints().With(over.ListenBrainz, over.Lastfm)
	keep := &keepers{
		accounts: accounts.NewManager(&accounts.ManagerOptions{
			Registry: srcs.registry, Queue: ctrl, Creds: creds, HTTP: client, DB: sess.Store, Settings: sess.Settings,
			Connector: srcs.connector,
		}),
		secrets:  creds,
		scrobble: scrobble.NewLinker(sess.Store, creds, ends, client),
		library: local.NewIndexer(&local.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: ff, Log: log, Progress: events.ScanProgress,
			Scanned: events.Scanned,
		}),
		stations:  stations.NewKeeper(sess.Store, events.StationsChanged),
		playlists: playlists.NewKeeper(playlists.NewLibrary(sess.Store), events.PlaylistsChanged),
		favorites: favorites.NewKeeper(favorites.NewLibrary(sess.Store), events.FavoritesChanged),
		history:   history.NewKeeper(history.NewLog(sess.Store), events.HistoryChanged),
	}

	own := gofi.NewSource(keep.playlists.Library)

	srcs.registry.Register(source.PlaylistsKey, source.Player{Open: own, Seek: nil, Warm: nil, Report: nil})

	return keep
}
