// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"context"
	"errors"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Controller is the part of the playback controller the widget watches and drives.
type Controller interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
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
//   - source: the key of the album's source, such as "local" or "navidrome:3".
//   - album: the album's ref in its source.
//
// Returns:
//   - string: the cover's path.
//   - bool: whether a file holds the cover now.
type ArtFinder func(source, album string) (string, bool)

// The widget's bus name, which the plasmoid, the D-Bus activation file and the systemd unit name
// too, and the widget in the log.
const (
	// BusName is gofi's well-known name on the session bus.
	BusName = "com.nickfedor.Gofi1"
	// integration names the widget in the log.
	integration = "Plasma widget"
)

// ErrNameTaken is returned when another process owns [BusName].
var ErrNameTaken = errors.New("another process owns " + BusName)

// The playback controller is what the widget drives.
var _ Controller = (*playback.Controller)(nil)

// Follow puts gofi on the session bus for its widget until ctx is canceled, as [Run] does, and
// logs why it stopped if it failed. A session without a bus is logged at Info, because gofi runs
// on without the widget.
//
// Parameters:
//   - ctx: cancellation for the widget's bus object.
//   - ctrl: the controller to watch and drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - app: opens the TUI and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures.
func Follow(ctx context.Context, ctrl Controller, art ArtFinder, app App, log *zerolog.Logger) {
	sessionbus.LogStopped(log, integration, Run(ctx, ctrl, art, app, log))
}
