// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"context"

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
	ctrl playback.Transport
	// art holds the covers, or is nil to show none.
	art Covers
	// names gives each source its name, or is nil to name none.
	names Names
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// log receives the failures that clients are not told of.
	log *zerolog.Logger
}

// Covers are the album covers the art cache keeps, as the media controls show them.
type Covers interface {
	// Path returns the file of an album's cover, once the cover is kept on disk. It never
	// fetches anything, so it may be called on every snapshot. It takes the key of the album's
	// source, such as "local" or "subsonic:3", and the album's ref in that source.
	Path(source, album string) (string, bool)
	// Stored tells of each cover the cache stores from now on, until ctx ends.
	Stored(ctx context.Context) <-chan struct{}
}

// Names gives a source the name gofi shows for it on the desktop, as accounts.Names does.
type Names interface {
	// Name returns the display name of the source with key, such as Navidrome for subsonic:3.
	Name(key string) string
}

// App is gofi serve as the media controls raise and quit it.
type App interface {
	// Raise opens the TUI.
	Raise(ctx context.Context) error
	// Quit stops gofi serve.
	Quit()
}

// The media controls follow playback and drive the controller.
var _ followers.Follower = (*MediaControls)(nil)

// New returns media controls.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - ctrl: the controller to drive.
//   - art: holds the covers, such as the art cache, or nil to show none.
//   - names: names the sources, or nil to name none.
//   - app: raises and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures that clients are not told of.
//
// Returns:
//   - *MediaControls: the media controls, which [followers.Supervise] runs.
func New(
	session *bus.Session, ctrl playback.Transport, art Covers, names Names, app App, log *zerolog.Logger,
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
