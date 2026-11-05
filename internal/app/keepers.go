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
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// keepers change what the running gofi keeps and tell the TUI of each change. They serve the
// TUI's views and flows and the commands over its socket alike.
type keepers struct {
	// accounts lists, adds and removes the sources. It also puts them in search.
	accounts *accounts.Manager
	// secrets holds the secrets store the flows keep credentials in.
	secrets *secrets.Holder
	// scrobble links and unlinks ListenBrainz and Last.fm.
	scrobble *scrobble.Linker
	// library keeps and scans the music folders.
	library *scan.Indexer
	// stations keeps the radio stations.
	stations *stations.Library
	// playlists keeps gofi's own playlists.
	playlists *playlists.Library
	// favorites keeps the favorites.
	favorites *favorites.Library
	// history keeps the plays.
	history *history.Log
}

// newKeepers returns the keepers of the running gofi. gofi's own playlists join the registry as
// the gofi source.
//
// Parameters:
//   - sess: the session with the settings and the store.
//   - srcs: the registered sources, the secrets store startup opened, and the kinds of server.
//   - ctrl: the controller, whose queue loses the songs of a removed source and gives an add to a
//     playlist its items.
//   - ff: the ffmpeg decoder, which the scans read lengths with, or nil.
//   - events: tell the TUI of each change.
//   - log: the logger for what the rescans of the music folders found.
//
// Returns:
//   - *keepers: the keepers.
func newKeepers(
	sess *session.Session, srcs *playerSources, ctrl *playback.Controller, ff *ffmpeg.Decoder, events *changes.Bus,
	log *zerolog.Logger,
) *keepers {
	path := sess.Dirs.SecretsFile()
	creds := secrets.NewHolder(srcs.creds, secrets.Locked(sess, path), secrets.KeepInFile(sess, path))
	client := srcs.http
	over := e2eenv.Read()
	ends := scrobble.DefaultEndpoints().With(over.ListenBrainz, over.Lastfm)
	favs := favorites.NewLibrary(sess.Store)
	keep := &keepers{
		accounts: accounts.NewManager(&accounts.ManagerOptions{
			Registry: srcs.registry, Removed: ctrl.RemoveSource, Creds: creds, HTTP: client, DB: sess.Store,
			Settings: sess.Settings, Kinds: srcs.kinds,
		}),
		secrets:  creds,
		scrobble: scrobble.NewLinker(sess.Store, creds, ends, client),
		library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: ff, Log: log, Progress: events.ScanProgress,
			Scanned: events.Scanned,
		}),
		stations:  stations.NewLibrary(sess.Store),
		playlists: playlists.NewLibrary(sess.Store),
		favorites: favs,
		history:   history.NewLog(sess.Store),
	}

	keep.stations.OnChange(events.StationsChanged)
	keep.playlists.OnChange(events.PlaylistsChanged)
	keep.playlists.UseQueue(ctrl.Saved)
	keep.favorites.OnChange(events.FavoritesChanged)
	keep.favorites.UseQueue(ctrl.Saved)
	keep.history.OnChange(events.HistoryChanged)

	return keep
}
