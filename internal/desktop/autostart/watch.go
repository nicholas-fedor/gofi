// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package autostart

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Unit is gofi's systemd user unit.
type Unit interface {
	// Installed reports whether the unit is installed.
	Installed(ctx context.Context) (bool, error)
	// Enabled reports whether the unit starts with the desktop session.
	Enabled(ctx context.Context) (bool, error)
	// Enable makes the unit start with the desktop session.
	Enable(ctx context.Context) error
	// Disable stops the unit starting with the desktop session.
	Disable(ctx context.Context) error
}

// SettingReader reads the setting and signals when settings change.
type SettingReader interface {
	// Bool returns a boolean setting's value.
	Bool(ctx context.Context, key string) (bool, error)
	// Changes returns a channel that receives a value after settings change, closed once ctx
	// ends.
	Changes(ctx context.Context) <-chan struct{}
}

// watcher applies the setting to the unit.
type watcher struct {
	// cfg holds the setting.
	cfg SettingReader
	// unit is gofi's unit.
	unit Unit
	// log receives what changed and the failures.
	log *zerolog.Logger
	// applied is the value applied last.
	applied bool
	// have reports whether any value was applied yet.
	have bool
}

// settingKey is whether gofi starts in the background at login.
const settingKey = "desktop.autostart"

// gofi's systemd user service is the unit, and gofi's settings are what the watch reads.
var (
	_ Unit          = systemd.User{}
	_ SettingReader = (*settings.Settings)(nil)
)

// Watch enables or disables unit as desktop.autostart says, now and after each change of it,
// until ctx ends. A unit that is not installed, or a system without systemd user services, is
// left alone. A failure is logged and the watch goes on, so the next change can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - unit: gofi's unit.
//   - log: receives what changed and the failures.
func Watch(ctx context.Context, cfg SettingReader, unit Unit, log *zerolog.Logger) {
	changes := cfg.Changes(ctx)
	watch := watcher{cfg: cfg, unit: unit, log: log, applied: false, have: false}

	for {
		watch.apply(ctx)

		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok {
				return
			}
		}
	}
}

// apply reads the setting and, when it differs from the value applied last, enables or disables
// the unit to match it. A failure leaves the value unapplied, so the next change tries again.
//
// Parameters:
//   - ctx: bounds the read and the calls.
func (w *watcher) apply(ctx context.Context) {
	on, err := w.cfg.Bool(ctx, settingKey)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read whether gofi starts at login")

		return
	}

	if w.have && on == w.applied {
		return
	}

	installed, err := w.unit.Installed(ctx)
	if err != nil || !installed {
		w.log.Debug().Err(err).Msg("no gofi service to start at login")

		w.have, w.applied = true, on

		return
	}

	enabled, err := w.unit.Enabled(ctx)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not tell whether gofi starts at login")

		return
	}

	if enabled != on {
		change := w.unit.Disable
		if on {
			change = w.unit.Enable
		}

		err = change(ctx)
		if err != nil {
			w.log.Warn().Err(err).Bool("on", on).Msg("could not change whether gofi starts at login")

			return
		}

		w.log.Info().Bool("on", on).Msg("changed whether gofi starts at login")
	}

	w.have, w.applied = true, on
}
