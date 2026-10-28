// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tty"
)

// ServerOptions is what [NewServer] builds a server with.
type ServerOptions struct {
	// Settings are the instance's own settings, whose watchers hear of every change a client
	// makes.
	Settings Configurer
	// Keeper makes the changes the source and library methods ask for, which the instance shows
	// at once.
	Keeper Keeper
	// Attacher runs the TUI on the terminals that attach, or is nil when gofi runs its own TUI.
	Attacher tty.Attacher
	// Quit stops gofi serve, or is nil when gofi runs its own TUI, which quits from there.
	Quit func()
	// Log receives connection failures.
	Log *zerolog.Logger
}
