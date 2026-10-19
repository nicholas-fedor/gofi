// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Controller is the part of the playback controller the tray watches and drives.
type Controller interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode playback.Repeat) error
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

// SettingReader reads whether the tray shows and signals when settings change.
type SettingReader interface {
	// Bool returns a boolean setting's value.
	Bool(ctx context.Context, key string) (bool, error)
	// Changes returns a channel that receives a value after settings change, closed once ctx
	// ends.
	Changes(ctx context.Context) <-chan struct{}
}

// The tray in the log and the setting that shows it.
const (
	// integration names the tray in the log.
	integration = "tray icon"
	// settingKey is whether the tray shows.
	settingKey = "desktop.tray"
)

// The playback controller is what the tray drives, and gofi's settings show it.
var (
	_ Controller    = (*playback.Controller)(nil)
	_ SettingReader = (*settings.Settings)(nil)
)

// Follow shows gofi serve in the system tray until ctx is canceled, as [Run] does, and logs
// why it stopped if it failed. A session without a bus is logged at Info, because gofi runs on
// without the tray.
//
// Parameters:
//   - ctx: cancellation for the tray.
//   - ctrl: the controller to watch and drive.
//   - app: opens the TUI and quits gofi serve.
//   - cfg: the settings, with desktop.tray.
//   - log: receives the failures.
func Follow(ctx context.Context, ctrl Controller, app App, cfg SettingReader, log *zerolog.Logger) {
	sessionbus.LogStopped(log, integration, Run(ctx, ctrl, app, cfg, log))
}
