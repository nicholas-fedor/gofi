// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// MediaControls puts gofi in the desktop's media controls through MPRIS.
type MediaControls struct {
	// session is the session bus connection the integrations share.
	session *bus.Session
	// ctrl receives the commands.
	ctrl Player
	// art finds the file of the current entry's cover, or is nil to show none.
	art ArtFinder
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// log receives the failures no client hears of.
	log *zerolog.Logger
}

// The media controls follow playback and drive the controller.
var (
	_ followers.Follower = (*MediaControls)(nil)
	_ Player             = (*playback.Controller)(nil)
)

// New returns media controls.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - ctrl: the controller to drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - app: raises and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures no client hears of.
//
// Returns:
//   - *MediaControls: the media controls, which [followers.Supervise] runs.
func New(session *bus.Session, ctrl Player, art ArtFinder, app App, log *zerolog.Logger) *MediaControls {
	return &MediaControls{session: session, ctrl: ctrl, art: art, app: app, log: log}
}

// Name names the media controls in the log.
//
// Returns:
//   - string: media controls.
func (m *MediaControls) Name() string {
	return "media controls"
}
