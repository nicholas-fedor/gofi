// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Controller is the part of the playback controller the tray drives.
type Controller interface {
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetVolume sets the output gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
}

// App is gofi serve as the tray opens and quits it.
type App interface {
	// Raise opens the TUI.
	Raise(ctx context.Context) error
	// Quit stops gofi serve.
	Quit()
}

// Icon shows gofi serve in the desktop's system tray.
type Icon struct {
	// session is the session bus connection the integrations share.
	session *bus.Session
	// ctrl receives the commands.
	ctrl Controller
	// app opens the TUI and quits gofi serve.
	app App
	// log receives the failures.
	log *zerolog.Logger
}

// The tray follows playback and drives the controller.
var (
	_ followers.Follower = (*Icon)(nil)
	_ Controller         = (*playback.Controller)(nil)
)

// New returns the tray icon.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - ctrl: the controller to drive.
//   - app: opens the TUI and quits gofi serve.
//   - log: receives the failures.
//
// Returns:
//   - *Icon: the icon, which [followers.Supervise] runs while desktop.tray is on.
func New(session *bus.Session, ctrl Controller, app App, log *zerolog.Logger) *Icon {
	return &Icon{session: session, ctrl: ctrl, app: app, log: log}
}

// Name names the tray in the log.
//
// Returns:
//   - string: tray icon.
func (i *Icon) Name() string {
	return "tray icon"
}
