// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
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

// Covers are the album covers the art cache keeps, as the media controls show them.
type Covers interface {
	// Path returns the file that holds the cover of an album, once the cover is kept on disk.
	// It never fetches anything, so it may be called on every snapshot. source is the key of the
	// album's source, such as "local" or "subsonic:3", and album its ref in that source.
	Path(source, album string) (string, bool)
	// Stored tells of each cover the cache stores from now on, until ctx ends.
	Stored(ctx context.Context) <-chan struct{}
}

// Names names a source as gofi shows it on the desktop, such as accounts.Names does.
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

// Player is the transport part of the playback controller, which the media controls drive.
type Player interface {
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Pause pauses output.
	Pause(ctx context.Context) error
	// Resume resumes output, or starts the current entry when stopped.
	Resume(ctx context.Context) error
	// Stop stops output and keeps the queue.
	Stop(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// Seek moves the current entry to pos.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the output gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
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
