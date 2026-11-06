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
	// art holds the covers, or is nil to show none.
	art Covers
	// names names the sources, or is nil to name none.
	names Names
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// log receives the failures no client hears of.
	log *zerolog.Logger
}

// ExtensionName is gofi's well-known name on the session bus and the interface of the extension
// beside MPRIS, which the Plasma widget reads. The D-Bus activation file and the systemd unit
// name it too.
const ExtensionName = "com.nickfedor.Gofi1"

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
//   - art: holds the covers, such as the art cache, or nil to show none.
//   - names: names the sources, or nil to name none.
//   - app: raises and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures no client hears of.
//
// Returns:
//   - *MediaControls: the media controls, which [followers.Supervise] runs.
func New(
	session *bus.Session, ctrl Player, art Covers, names Names, app App, log *zerolog.Logger,
) *MediaControls {
	return &MediaControls{session: session, ctrl: ctrl, art: art, names: names, app: app, log: log}
}

// Name names the media controls in the log.
//
// Returns:
//   - string: media controls.
func (m *MediaControls) Name() string {
	return "media controls"
}
