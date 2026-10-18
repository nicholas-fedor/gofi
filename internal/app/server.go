// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// newServer returns the IPC server of the running gofi, which changes the settings, the sources
// in search, the stations, the index, the podcasts, gofi's own playlists, the favorites and the
// history through the keepers the TUI lists them from.
//
// Parameters:
//   - ctrl: the controller the commands drive.
//   - sess: the session with the settings and the store.
//   - srcs: the holder of the YouTube source that plays links, and the podcasts.
//   - keep: the keepers.
//   - events: tell the TUI of a source a command puts in search.
//   - log: the logger for the server's failures.
//
// Returns:
//   - *ipc.Server: the server, not yet serving.
func newServer(
	ctrl *playback.Controller, sess *session.Session, srcs *playerSources, keep *keepers, events *tui.Events,
	log *zerolog.Logger,
) *ipc.Server {
	items := ipc.Resolvers{
		PathResolver: local.NewCatalog(sess.Store, sources.LocalKey), StationResolver: keep.stations,
		LinkResolver: srcs.links,
	}
	changes := ipc.Keepers{
		SourcePicker: accounts.NewSearchPicker(keep.accounts, events.SearchChanged), StationKeeper: keep.stations,
		LibraryScanner: keep.library,
	}

	return ipc.NewServer(&ipc.ServerOptions{
		Ctrl: ctrl, Items: items, Settings: sess.Settings, Keeper: changes, Podcasts: srcs.pods,
		Playlists: keep.playlists, Favorites: keep.favorites, History: keep.history, Log: log,
	})
}
