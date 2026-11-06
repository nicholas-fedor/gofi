// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// Controller is the part of the playback controller the widget drives.
type Controller interface {
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// Seek moves the current entry to pos.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the output gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode playback.Repeat) error
}

// App is gofi serve as the widget opens and quits it.
type App interface {
	// Raise opens the TUI.
	Raise(ctx context.Context) error
	// Quit stops gofi serve.
	Quit()
}

// ArtFinder returns the file that holds the cover of an album, once the cover is kept on disk.
// It never fetches anything, so it may be called on every snapshot.
//
// Parameters:
//   - source: the key of the album's source, such as "local" or "subsonic:3".
//   - album: the album's ref in its source.
//
// Returns:
//   - string: the cover's path.
//   - bool: whether a file holds the cover now.
type ArtFinder func(source, album string) (string, bool)

// Object is gofi's object on the session bus for its Plasma widget.
type Object struct {
	// session is the session bus connection the integrations share.
	session *bus.Session
	// ctrl receives the commands.
	ctrl Controller
	// art finds the covers' files, or is nil.
	art ArtFinder
	// app opens the TUI and quits gofi serve, or is nil.
	app App
	// log receives the failures.
	log *zerolog.Logger
}

// BusName is gofi's well-known name on the session bus, which the plasmoid, the D-Bus activation
// file and the systemd unit name too.
const BusName = "com.nickfedor.Gofi1"

// The widget's object follows playback and drives the controller.
var (
	_ followers.Follower = (*Object)(nil)
	_ Controller         = (*playback.Controller)(nil)
)

// New returns the widget's object.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - ctrl: the controller to drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - app: opens the TUI and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures.
//
// Returns:
//   - *Object: the object, which [followers.Supervise] runs.
func New(session *bus.Session, ctrl Controller, art ArtFinder, app App, log *zerolog.Logger) *Object {
	return &Object{session: session, ctrl: ctrl, art: art, app: app, log: log}
}

// Name names the widget in the log.
//
// Returns:
//   - string: Plasma widget.
func (o *Object) Name() string {
	return "Plasma widget"
}
