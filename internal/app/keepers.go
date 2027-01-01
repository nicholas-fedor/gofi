// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"os"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// keepers change what the running gofi keeps and tell the TUI of each change. They serve the
// TUI's views and flows and the commands over its socket alike.
type keepers struct {
	// accounts lists, adds, and removes the sources, and puts them in search.
	accounts *manager.Manager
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
//   - ctrl: the controller, whose queue loses the songs of a removed source. The favorites get
//     their current item from it, and an add to a playlist its items.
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
	creds, client := srcs.secrets, srcs.http
	favs := favorites.NewLibrary(sess.Store, ctrl.Saved, favorites.NewStoreChecker(sess.Store, os.Stat))
	keep := &keepers{
		accounts: manager.New(&manager.Options{
			Registry: srcs.registry, Removed: ctrl.RemoveSource, Creds: creds, HTTP: client, DB: sess.Store,
			Settings: sess.Settings, Kinds: srcs.kinds, Copies: srcs.copies,
		}),
		secrets:  creds,
		scrobble: scrobble.NewLinker(sess.Store, creds, srcs.scrobbling, client),
		library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: ff, Log: log, Progress: events.ScanProgress,
			Scanned: events.Scanned, Articles: srcs.articles.Current,
		}),
		stations:  stations.NewLibrary(sess.Store),
		playlists: playlists.NewLibrary(sess.Store, ctrl.Saved, availability.New(sess.Store, os.Stat)),
		favorites: favs,
		history:   history.NewLog(sess.Store),
	}

	keep.stations.OnChange(events.StationsChanged)
	keep.playlists.OnChange(events.PlaylistsChanged)
	keep.favorites.OnChange(events.FavoritesChanged)
	keep.favorites.UseServers(srcs.registry.Stars)
	keep.favorites.UseSince(srcs.registry.Since)
	srcs.copies.UseFavorites(keep.favorites)
	keep.history.OnChange(events.HistoryChanged)
	keep.history.UseSince(srcs.registry.Since)

	return keep
}
