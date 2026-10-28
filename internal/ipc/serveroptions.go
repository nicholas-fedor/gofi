// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tty"
)

// ServerOptions is what [NewServer] builds a server with. The podcasts are nil for a server that
// offers none of their methods.
type ServerOptions struct {
	// Player plays the items of a podcast episode and waits until the entry opens.
	Player Player
	// Settings are the instance's own settings, whose watchers hear of every change a client
	// makes.
	Settings Configurer
	// Keeper makes the changes the source, radio and library methods ask for, which the instance
	// shows at once.
	Keeper Keeper
	// Podcasts makes the changes the podcast methods ask for.
	Podcasts PodcastKeeper
	// Attacher runs the TUI on the terminals that attach, or is nil when gofi runs its own TUI.
	Attacher tty.Attacher
	// Quit stops gofi serve, or is nil when gofi runs its own TUI, which quits from there.
	Quit func()
	// Log receives connection failures.
	Log *zerolog.Logger
}
