// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tty"
)

// ServerOptions is what [NewServer] builds a server with. The podcasts, the playlists, the
// favorites and the history are each nil for a server that offers none of their methods.
type ServerOptions struct {
	// Ctrl is the controller the playback methods drive.
	Ctrl Controller
	// Items turns the paths, stations and links clients send into queue items.
	Items Resolver
	// Settings are the instance's own settings, whose watchers hear of every change a client
	// makes.
	Settings Configurer
	// Keeper makes the changes the source, radio and library methods ask for, which the instance
	// shows at once.
	Keeper Keeper
	// Podcasts makes the changes the podcast methods ask for.
	Podcasts PodcastKeeper
	// Playlists makes the changes the playlist methods ask for.
	Playlists PlaylistKeeper
	// Favorites makes the changes the favorite methods ask for.
	Favorites FavoriteKeeper
	// History clears the plays the history method asks to clear.
	History HistoryKeeper
	// Attacher runs the TUI on the terminals that attach, or is nil when gofi runs its own TUI.
	Attacher tty.Attacher
	// Quit stops gofi serve, or is nil when gofi runs its own TUI, which quits from there.
	Quit func()
	// Log receives connection failures.
	Log *zerolog.Logger
}
